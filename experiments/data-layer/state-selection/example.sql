-- New database with 01_kernel.sql, 02_oracle.sql and generated/compact.sql loaded.
BEGIN;
SET LOCAL search_path=ps,pg_catalog;
SELECT apply_compact(100,0,'initial','all',true,
 '[{"id":1,"p":0,"ref":0,"x":0,"del":false},
   {"id":2,"p":0,"ref":0,"x":4,"del":false},
   {"id":3,"p":0,"ref":0,"x":8,"del":false}]');
SELECT assert_head(100);
SELECT b,n,total,mn,nd FROM result WHERE t=100 ORDER BY b;
SELECT apply_compact(100,1,'correction','all',true,
 '[{"id":3,"p":0,"ref":0,"x":11,"del":false}]');
SELECT assert_head(100);
SELECT b,n,total,mn,nd FROM result WHERE t=100 ORDER BY b;
SELECT count(*) AS materialized_member_rows FROM member WHERE t=100;
ROLLBACK;
