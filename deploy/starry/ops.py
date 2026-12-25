"""Run from deploy/starry. Never starts a trader or overwrites a database."""
import argparse
import base64
import datetime as dt
import os
from pathlib import Path
import secrets
import sqlite3
import subprocess
from contextlib import closing

APP = Path('state/app')
DB = APP / 'data/data.db'


def create(path, value, mode=0o600):
    with path.open('x') as f:
        f.write(value)
    path.chmod(mode)


def bootstrap():
    if Path('.env').exists() or Path('state').exists():
        raise SystemExit('Existing state or .env; refusing to regenerate keys')
    if not os.getuid():
        raise SystemExit('Use a dedicated non-root Linux user')
    pem = subprocess.check_output(['openssl', 'genrsa', '2048']).decode().replace('\n', '\\n')
    key = base64.b64encode(secrets.token_bytes(32)).decode()
    DB.parent.mkdir(parents=True)
    create(APP / '.env', f'JWT_SECRET={secrets.token_hex(48)}\nDATA_ENCRYPTION_KEY={key}\nRSA_PRIVATE_KEY="{pem}"\n')
    Path('state/pg').mkdir()
    for name in ['admin', 'reader']:
        # Compose bind-mounted secrets must be readable by the postgres container user.
        # Both parent directories on the host are mode 0700.
        create(Path('state/pg') / name, secrets.token_hex(32), 0o444)
    create(Path('.env'), f'STARRY_UID={os.getuid()}\nSTARRY_GID={os.getgid()}\nWEB_PORT=8980\nREGISTRATION_ENABLED=false\nMAX_USERS=1\n')


def readonly(file):
    return closing(sqlite3.connect(file.resolve().as_uri()+'?mode=ro', uri=True, timeout=15))


def verify(db):
    if db.execute('PRAGMA integrity_check').fetchall() != [('ok',)]:
        raise ValueError('SQLite integrity check failed')
    return db.execute('SELECT count(*) FROM decision_records').fetchone()[0]


def snapshot(source, dest, restore=False):
    with readonly(source) as db:
        if restore:
            verify(db)
            if db.execute('SELECT count(*) FROM traders WHERE is_running != 0').fetchone()[0]:
                raise ValueError('Backup contains auto-start traders; restore refused')
        if any(Path(str(dest)+s).exists() for s in ['-wal','-shm','-journal']):
            raise FileExistsError('SQLite sidecars exist')
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.touch(mode=0o600, exist_ok=False)
        with closing(sqlite3.connect(dest)) as target:
            db.backup(target)
            return verify(target)


def report_sql(source):
    with readonly(source) as db:
        rows = db.execute('''SELECT date(timestamp), count(*), sum(CASE WHEN success THEN 1 ELSE 0 END),
            round(avg(coalesce(ai_request_duration_ms, 0)), 2) FROM decision_records
            GROUP BY date(timestamp) ORDER BY 1''').fetchall()
    # No credentials, prompts, identifiers, tool data or raw timestamps leave SQLite.
    lines = ['BEGIN;', 'TRUNCATE public.decision_daily;', 'COPY public.decision_daily FROM STDIN;']
    for day, count, ok, ms in rows:
        lines.append(f'{dt.date.fromisoformat(day)}\t{int(count)}\t{int(ok)}\t{float(ms):.2f}')
    lines += [r'\.', 'COMMIT;']
    return '\n'.join(lines)+'\n'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    cmd = parser.add_subparsers(dest='action', required=True)
    for name in ['init', 'backup', 'sync']:
        cmd.add_parser(name)
    cmd.add_parser('verify').add_argument('file', type=Path)
    restore = cmd.add_parser('restore')
    restore.add_argument('source', type=Path)
    restore.add_argument('new_file', type=Path)
    args = parser.parse_args()
    os.umask(0o077)
    if args.action == 'init':
        bootstrap()
    elif args.action == 'backup':
        path = Path('state/backups')/dt.datetime.now(dt.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ.db')
        print(path, snapshot(DB, path), 'decisions')
    elif args.action == 'verify':
        with readonly(args.file) as db:
            print('Integrity OK:', verify(db), 'decisions')
    elif args.action == 'restore':
        print('Restored:', snapshot(args.source, args.new_file, True), 'decisions')
    else:
        subprocess.run(['docker','compose','--profile','analytics','exec','-T','reports',
                        'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','starry'],
                       text=True, input=report_sql(DB), check=True)


if __name__ == '__main__':
    main()
