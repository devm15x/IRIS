"""IRIS bulk importer v4: URLs and local HTML. Requires: pip install trafilatura beautifulsoup4"""
import argparse
from datetime import datetime
import hashlib
import json
import re
import sqlite3
import textwrap
import unicodedata
from pathlib import Path
from urllib.parse import urlsplit, quote

import trafilatura
from bs4 import BeautifulSoup

MAX_WIDTH = 80


def ascii_text(value):
    value = str(value or '').translate(str.maketrans({
        '\u2018': "'", '\u2019': "'", '\u201c': '"', '\u201d': '"',
        '\u2013': '-', '\u2014': '--', '\u2026': '...', '\u00a0': ' ',
        '\u00d7': 'x', '\u00f7': '/', '\u00b1': '+/-', '\u00b0': ' deg',
        '\u2022': '*', '\u2192': '->', '\u2190': '<-',
    }))
    value = unicodedata.normalize('NFKD', value).encode('ascii', 'ignore').decode('ascii')
    return ''.join(c for c in value if c in '\n\t' or 32 <= ord(c) <= 126).strip()


def missing(value):
    return ascii_text(value).strip().lower() in ('', 'unknown', 'none', 'n/a', 'null', 'untitled', 'unknown author', 'anonymous')


def site_author_from_url(url):
    host = (urlsplit(url).hostname or '').lower()
    if host.startswith('www.'):
        host = host[4:]
    parts = host.split('.')
    if len(parts) >= 3 and parts[-2] in ('co', 'org', 'gov', 'edu', 'ac', 'com', 'net'):
        core = parts[-3]
    elif len(parts) >= 2:
        core = parts[-2]
    else:
        core = host
    return {'wikipedia': 'Wikipedia', 'wikibooks': 'Wikibooks', 'osdev': 'OSDev', 'archlinux': 'Arch Linux', 'go': 'Go', 'gutenberg': 'Gutenberg'}.get(core, core.capitalize() if core else host)


def is_web_url(value):
    try:
        parts = urlsplit(value)
        return parts.scheme.lower() in ('http', 'https') and bool(parts.hostname)
    except ValueError:
        return False


def load_source(entry, list_dir):
    """Return (HTML, stable source ID, original web URL, fallback title)."""
    if is_web_url(entry):
        html = trafilatura.fetch_url(entry)
        if not html:
            raise ValueError('Download failed')
        return html, entry, entry, entry

    # Non-URLs are treated as HTML paths relative to the URL list.
    path = Path(entry.strip('"')).expanduser()
    if not path.is_absolute():
        path = list_dir / path
    path = path.resolve()
    if path.suffix.lower() not in ('.html', '.htm'):
        raise ValueError('Expected an HTTP(S) URL or a local .html/.htm file')
    if not path.is_file():
        raise ValueError(f'Local HTML file not found: {path.name}')

    # Parse bytes to honour the encoding declared by the saved page.
    soup = BeautifulSoup(path.read_bytes(), 'html.parser')
    original_url = None
    canonical = soup.find('link', rel='canonical')
    og_url = soup.find('meta', attrs={'property': 'og:url'})
    for candidate in (
        canonical.get('href') if canonical else None,
        og_url.get('content') if og_url else None,
    ):
        if candidate and is_web_url(candidate):
            original_url = candidate
            break

    # Local files have their own identities: they never overwrite a web
    # record just because the saved page advertises the same canonical URL.
    # Avoid storing an absolute personal filesystem path in the database.
    try:
        name = path.relative_to(list_dir).as_posix()
    except ValueError:
        fingerprint = hashlib.sha256(str(path).encode('utf-8')).hexdigest()
        name = path.name + '#' + fingerprint
    source_id = 'local:' + quote(name, safe='/')
    title = soup.title.get_text(' ', strip=True) if soup.title else path.stem
    return str(soup), source_id, original_url, title or path.stem


def wrap_paragraph(line, width=MAX_WIDTH):
    if not line.strip():
        return ''
    return textwrap.fill(
        line,
        width=width,
        break_long_words=True,
        break_on_hyphens=False,
    )


def render_box_table(rows, max_width=MAX_WIDTH):
    # Filter out completely empty rows
    rows = [r for r in rows if any(cell.strip() for cell in r)]
    if not rows:
        return ''

    col_count = max(len(r) for r in rows)
    for r in rows:
        r.extend([''] * (col_count - len(r)))

    # Overhead per row: "| " + " | "*(cols-1) + " |" = 3*cols + 1 chars
    overhead = 3 * col_count + 1
    avail = max(col_count * 4, max_width - overhead)
    natural = [max(1, max(len(r[c]) for r in rows)) for c in range(col_count)]

    if sum(natural) <= avail:
        widths = natural
    else:
        widths = [max(4, int(avail * (w / max(1, sum(natural))))) for w in natural]
        while sum(widths) > avail:
            idx = widths.index(max(widths))
            widths[idx] -= 1

    border = '+' + '+'.join('-' * (w + 2) for w in widths) + '+'
    out = [border]
    for r in rows:
        wrapped_cells = [
            textwrap.wrap(r[c], width=widths[c], break_long_words=True) or ['']
            for c in range(col_count)
        ]
        row_height = max(len(cell) for cell in wrapped_cells)
        for line_idx in range(row_height):
            line_parts = []
            for c in range(col_count):
                text_part = wrapped_cells[c][line_idx] if line_idx < len(wrapped_cells[c]) else ''
                line_parts.append(text_part.ljust(widths[c]))
            out.append('| ' + ' | '.join(line_parts) + ' |')
        out.append(border)
    return '\n'.join(out)


def extract_html_tables_and_clean_html(html):
    soup = BeautifulSoup(html, 'html.parser')
    tables_rendered = []

    for tbl in reversed(soup.find_all('table')):
        if tbl.attrs is None:
            continue
        # Skip layout/navbox tables that aren't content/infobox tables
        classes = ' '.join(tbl.get('class') or []).lower()
        if any(skip in classes for skip in ('navbox', 'metadata', 'ambox', 'mbox', 'sidebar')):
            tbl.decompose()
            continue

        rows = []
        for tr in tbl.find_all('tr'):
            # Only grab direct cells of this row (avoid nested table duplication)
            cells = tr.find_all(['th', 'td'], recursive=False)
            if not cells:
                continue
            row_vals = []
            for cell in cells:
                # Clean citation brackets like [1], [2] and collapse whitespace
                for sup in cell.find_all('sup'):
                    sup.decompose()
                txt = ' '.join(cell.get_text(' ', strip=True).split())
                row_vals.append(ascii_text(txt))
            if any(row_vals):
                rows.append(row_vals)

        rendered = render_box_table(rows, max_width=MAX_WIDTH)
        if rendered:
            tables_rendered.append(rendered)
        tbl.decompose()

    return str(soup), tables_rendered


def format_prose(text, max_width=MAX_WIDTH):
    lines = text.splitlines()
    out = []
    for line in lines:
        # Remove stray markdown table pipes if trafilatura left any behind
        if line.strip().startswith('|') and line.strip().endswith('|'):
            continue
        # Strip inline citation markers like [1], [12]
        cleaned = re.sub(r'\[\d+\]', '', line)
        out.append(wrap_paragraph(cleaned, width=max_width))
    return '\n'.join(out)


def content_hash(title, author, date, content):
    payload = '\x00'.join([title, author, date, content]).encode('utf-8')
    return hashlib.sha256(payload).hexdigest()


def ensure_schema(db):
    db.execute('SELECT title, author, date, content FROM records LIMIT 0')
    cols = {row[1] for row in db.execute('PRAGMA table_info(imported_urls)').fetchall()}
    if not cols:
        db.execute('CREATE TABLE imported_urls (url TEXT PRIMARY KEY, record_id INTEGER, content_hash TEXT)')
        db.commit()
        return
    if 'content_hash' not in cols or 'record_id' not in cols:
        db.execute('ALTER TABLE imported_urls RENAME TO imported_urls_old')
        db.execute('CREATE TABLE imported_urls (url TEXT PRIMARY KEY, record_id INTEGER, content_hash TEXT)')
        db.execute('''
            INSERT INTO imported_urls (url, record_id, content_hash)
            SELECT o.url,
                   NULL,
                   NULL
            FROM imported_urls_old o
        ''')
        db.execute('DROP TABLE imported_urls_old')
        db.commit()


def main():
    parser = argparse.ArgumentParser(description='IRIS bulk import utility')
    parser.add_argument('urls', nargs='?', default='urls.txt')
    parser.add_argument('--db', default='database.db')
    args = parser.parse_args()
    list_path = Path(args.urls).resolve()
    urls = list(dict.fromkeys(
        line.strip()
        for line in list_path.read_text(encoding='utf-8-sig').splitlines()
        if line.strip() and not line.lstrip().startswith('#')
    ))
    db_path = Path(args.db).resolve()
    if not db_path.is_file():
        parser.error(f'Database not found: {db_path}')

    imported = updated = skipped = failed = 0
    print(f'IRIS BULK IMPORT UTILITY\n{len(urls)} sources queued.\n')
    backup = db_path.with_name(db_path.name + "." + datetime.now().strftime("%Y%m%d-%H%M%S-%f") + ".bak")
    with sqlite3.connect(db_path.as_uri() + "?mode=ro", uri=True) as source, sqlite3.connect(backup) as dest:
        source.backup(dest)
    print(f"Backup: {backup}")
    with sqlite3.connect(db_path.as_uri() + '?mode=rw', uri=True, timeout=10) as db:
        ensure_schema(db)
        for i, url in enumerate(urls, 1):
            print(f'[{i}/{len(urls)}] {url}', flush=True)
            try:
                html, url, original_url, fallback_title = load_source(url, list_path.parent)

                clean_html, tables = extract_html_tables_and_clean_html(html)

                result = trafilatura.extract(
                    clean_html,
                    url=original_url,
                    output_format='json',
                    with_metadata=True,
                    include_comments=False,
                    include_tables=False,
                    favor_recall=True,
                )
                if not result:
                    raise ValueError('No article extracted')
                data = json.loads(result)
                if not isinstance(data, dict):
                    raise ValueError('No valid article metadata extracted')

                raw_content = ascii_text(data.get('text') or data.get('raw_text'))
                if not raw_content and not tables:
                    raise ValueError('No ASCII article text extracted')

                title = ascii_text(data.get('title'))
                if title.lower() in ('', 'unknown', 'none', 'n/a', 'untitled'):
                    title = ascii_text(fallback_title) or 'Local document'
                site_author = site_author_from_url(original_url) if original_url else 'Local HTML'
                extracted_author = ascii_text(data.get('author'))
                if missing(extracted_author) or site_author.lower() == 'wikipedia':
                    author = site_author
                else:
                    author = extracted_author

                if missing(author):
                    author = site_author
                date = ascii_text(data.get('date'))
                prose = format_prose(raw_content, max_width=MAX_WIDTH)

                sections = [title]
                if tables:
                    # Place infobox/first table right under title just like your VT100 record
                    sections.append(tables[0])
                if prose:
                    sections.append(prose)
                if len(tables) > 1:
                    sections.extend(tables[1:])
                if original_url and url != original_url:
                    sections.append('Original URL: ' + ascii_text(original_url))
                sections.append('Source: ' + ascii_text(url))

                content = '\n\n'.join(sections)

                with db:
                    db.execute('BEGIN IMMEDIATE')
                    existing = db.execute(
                        'SELECT record_id, content_hash FROM imported_urls WHERE url = ?', (url,)
                    ).fetchone()
                    if existing:
                        # Require an exact source footer and a unique matching record.
                        footer = '\nSource: ' + ascii_text(url)
                        matches = db.execute(
                            'SELECT rowid, title, author, date, content FROM records WHERE substr(rtrim(content), -length(?)) = ?',
                            (footer, footer)
                        ).fetchall()
                        if len(matches) != 1:
                            raise ValueError('Cannot identify exactly one original record; left unchanged')
                        old_id, old_title, old_author, old_date, old_content = matches[0]
                        if existing[0] is not None and existing[0] != old_id:
                            raise ValueError('Record ID mismatch; left unchanged')
                        if missing(data.get('title')):
                            title = old_title or title
                        if missing(extracted_author) and site_author.lower() != 'wikipedia':
                            author = old_author if not missing(old_author) and old_author != 'Local HTML' else site_author
                        if missing(author):
                            author = site_author
                        if missing(date):
                            date = old_date or date
                        sections[0] = title
                        content = '\n\n'.join(sections)
                        if len(content) < len(old_content or '') * 0.8:
                            raise ValueError('New extraction substantially shorter; left unchanged')
                        digest = content_hash(title, author, date, content)
                        if (title, author, date, content) == (old_title, old_author, old_date, old_content):
                            skipped += 1
                            print('  SKIPPED: unchanged')
                            continue
                        cur = db.execute('UPDATE records SET title=?, author=?, date=?, content=? WHERE rowid=?',
                                         (title, author, date, content, old_id))
                        if cur.rowcount != 1:
                            raise ValueError('Expected exactly one updated record')
                        record_id = old_id
                    else:
                        digest = content_hash(title, author, date, content)
                        cur = db.execute('INSERT INTO records (title, author, date, content) VALUES (?, ?, ?, ?)',
                                         (title, author, date, content))
                        record_id = cur.lastrowid
                    db.execute('INSERT OR REPLACE INTO imported_urls (url, record_id, content_hash) VALUES (?, ?, ?)',
                               (url, record_id, digest))

                if existing:
                    updated += 1
                    print(f'  UPDATED: {title} ({author})')
                else:
                    imported += 1
                    print(f'  OK: {title} ({author})')
            except Exception as exc:
                failed += 1
                print(f'  FAILED: {exc}')

    print(f'\nImported: {imported} | Updated: {updated} | Skipped: {skipped} | Failed: {failed}')
    return 1 if failed else 0


if __name__ == '__main__':
    raise SystemExit(main())
