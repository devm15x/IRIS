"""IRIS bulk article importer. Requires: pip install trafilatura"""
import argparse
import json
import sqlite3
import unicodedata
from pathlib import Path
from urllib.parse import urlsplit

import trafilatura


def ascii_text(value):
    value = str(value or '').translate(str.maketrans({
        '\u2018': "'", '\u2019': "'", '\u201c': '"', '\u201d': '"',
        '\u2013': '-', '\u2014': '--', '\u2026': '...', '\u00a0': ' ',
    }))
    value = unicodedata.normalize('NFKD', value).encode('ascii', 'ignore').decode('ascii')
    return ''.join(c for c in value if c in '\n\t' or 32 <= ord(c) <= 126).strip()


def main():
    parser = argparse.ArgumentParser(description='IRIS bulk import utility')
    parser.add_argument('urls', nargs='?', default='urls.txt')
    parser.add_argument('--db', default='database.db')
    args = parser.parse_args()
    urls = list(dict.fromkeys(line.strip() for line in Path(args.urls).read_text(encoding='utf-8-sig').splitlines() if line.strip() and not line.lstrip().startswith('#')))
    db_path = Path(args.db).resolve()
    if not db_path.is_file():
        parser.error(f'Database not found: {db_path}')
    imported = skipped = failed = 0
    print(f'IRIS BULK IMPORT UTILITY\n{len(urls)} URLs queued.\n')
    with sqlite3.connect(db_path.as_uri() + '?mode=rw', uri=True, timeout=10) as db:
        db.execute('SELECT title, author, date, content FROM records LIMIT 0')
        db.execute('CREATE TABLE IF NOT EXISTS imported_urls (url TEXT PRIMARY KEY)')
        db.commit()
        for i, url in enumerate(urls, 1):
            print(f'[{i}/{len(urls)}] {url}', flush=True)
            try:
                parsed = urlsplit(url)
                if parsed.scheme not in ('http', 'https') or not parsed.hostname:
                    raise ValueError('Expected an HTTP or HTTPS URL')
                if db.execute('SELECT 1 FROM imported_urls WHERE url = ?', (url,)).fetchone():
                    skipped += 1
                    print('  SKIPPED: already imported')
                    continue
                html = trafilatura.fetch_url(url)
                if not html:
                    raise ValueError('Download failed')
                result = trafilatura.extract(html, url=url, output_format='json', with_metadata=True, include_comments=False, include_tables=True, favor_recall=True)
                if not result:
                    raise ValueError('No article extracted')
                data = json.loads(result)
                content = ascii_text(data.get('text') or data.get('raw_text'))
                if not content:
                    raise ValueError('No ASCII article text extracted')
                title = ascii_text(data.get('title')) or ascii_text(url)
                author = ascii_text(data.get('author')) or 'Unknown'
                date = ascii_text(data.get('date'))
                content += '\n\nSource: ' + ascii_text(url)
                with db:
                    db.execute('INSERT INTO records (title, author, date, content) VALUES (?, ?, ?, ?)', (title, author, date, content))
                    db.execute('INSERT INTO imported_urls (url) VALUES (?)', (url,))
                imported += 1
                print(f'  OK: {title}')
            except Exception as exc:
                failed += 1
                print(f'  FAILED: {exc}')
    print(f'\nImported: {imported} | Skipped: {skipped} | Failed: {failed}')
    return 1 if failed else 0


if __name__ == '__main__':
    raise SystemExit(main())
