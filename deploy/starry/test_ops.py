import sqlite3
import tempfile
import unittest
from contextlib import closing
from pathlib import Path

from ops import snapshot, report_sql


class Tests(unittest.TestCase):
    def test_wal_aggregation_and_restore(self):
        with tempfile.TemporaryDirectory(dir='.') as folder:
            src, copy, restored = [Path(folder)/x for x in ('in.db','copy.db','check.db')]
            with closing(sqlite3.connect(src)) as db:
                db.executescript('''PRAGMA journal_mode=WAL;
                    CREATE TABLE traders(is_running INTEGER);
                    CREATE TABLE decision_records(timestamp TEXT,success INTEGER,ai_request_duration_ms INTEGER,input_prompt TEXT);
                    INSERT INTO decision_records VALUES('2026-01-01T01:00:00+08:00',1,200,'private'),('2025-12-31T20:00:00Z',0,100,'secret');''')
                self.assertEqual(snapshot(src,copy),2)
                self.assertEqual(snapshot(copy,restored,True),2)
                self.assertRaises(FileExistsError,snapshot,copy,restored,True)
                sql = report_sql(restored)
                self.assertIn('2025-12-31\t2\t1\t150.00',sql)
                self.assertNotIn('secret',sql)
                db.executescript('INSERT INTO traders VALUES (1);')
                self.assertRaises(ValueError,snapshot,src,Path(folder)/'blocked.db',True)

if __name__=='__main__':
    unittest.main()
