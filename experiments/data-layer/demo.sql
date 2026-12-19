-- Run on a fresh schema after 01 and 02. All examples are rolled back.
BEGIN;
SET LOCAL search_path=ps,pg_catalog;
SELECT apply_batch(77,0,'a','map',true,
 '[{"id":1,"p":1,"ref":1,"x":0,"del":false},
   {"id":2,"p":1,"ref":2,"x":4,"del":false},
   {"id":3,"p":1,"ref":3,"x":8,"del":false}]',
 '[{"ref":1,"label":9,"del":false},{"ref":3,"label":9,"del":false}]');
SELECT assert_head(77);
SELECT * FROM full_at(77,1) ORDER BY 1,2,3;
SELECT apply_batch(77,1,'b','map',true,'[{"id":3,"p":1,"ref":3,"x":11,"del":false}]');
SELECT assert_head(77);
SELECT id,reason FROM candidate WHERE t=77 AND e=2 ORDER BY id;
SELECT id,sgn,p,g,b,x FROM contribution WHERE t=77 AND e=2 ORDER BY id,sgn;
SELECT apply_batch(77,2,'c','map',true,'[]','[{"ref":2,"label":9,"del":false}]');
SELECT assert_head(77);
SELECT apply_batch(77,3,'d','all',false);
SELECT assert_head(77);
SELECT apply_batch(77,4,'e','ref',false);
SELECT assert_head(77);
SELECT apply_batch(77,5,'f','ref',false,'[{"id":3,"p":0,"ref":1,"x":null,"del":false}]');
SELECT assert_head(77);
SELECT * FROM result WHERE t=77 ORDER BY p,g,b;
SELECT * FROM full_at(77,1) ORDER BY 1,2,3;
ROLLBACK;
