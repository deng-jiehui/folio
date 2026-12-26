# 只用固定的常量与内联行集。两台服务仅使用本机镜像、回环网络与内存目录。
[CmdletBinding()]
param()
$ErrorActionPreference='Stop'
function Confirm-SampleRows([string]$Database,[string[]]$Rows,[string[]]$Expected){
    if($Rows.Count -ne 1+$Expected.Count -or !$Rows[0] -or ($Rows[1..($Rows.Count-1)] -join ' / ') -cne ($Expected -join ' / ')){
        throw "$Database 样例结果不匹配，实际 $($Rows -join ' / ')"
    }
    Write-Host $Database $Rows[0] $Expected.Count '项通过' ($Expected -join ' / ')
}
function Invoke-IsolatedSQL([string]$Database,[string]$Image,[string]$Variable,[string]$Directory,[string]$Command,[string]$Sql,[string[]]$Expected) {
    $id=$null
    $previous=[Environment]::GetEnvironmentVariable($Variable)
    try{
        try{
            [Environment]::SetEnvironmentVariable($Variable,[Guid]::NewGuid().ToString('N'))
            $container=docker run --rm -d --pull never --network none --tmpfs "$($Directory):size=768m" -e $Variable $Image
            if($LASTEXITCODE -or $container -notmatch '^[a-f0-9]{64}$'){throw "$Database 未能启动临时实例"}
            $id=$container
        }finally{
            if($null -eq $previous){[Environment]::SetEnvironmentVariable($Variable,[NullString]::Value)}
            else{[Environment]::SetEnvironmentVariable($Variable,$previous)}
        }
        $ready=$false
        for($i=0;$i -lt 100;$i++){
            $probe='SELECT 1;' | docker exec -i $id sh -c ($Command+' 2>/dev/null')
            if(!$LASTEXITCODE -and $probe -eq '1'){$ready=$true;break}
            Start-Sleep -Milliseconds 500
        }
        if(!$ready){throw "$Database 未就绪"}
        $values=$Sql|docker exec -i $id sh -c $Command
        if($LASTEXITCODE){throw "$Database 执行失败"}
        Confirm-SampleRows $Database $values $Expected
    }finally{
        if($id){
            $null=docker stop $id
            if($LASTEXITCODE){throw "$Database 临时实例未能停止"}
        }
    }
}
$local=@'
SELECT sqlite_version();
SELECT substr('abcde',-2);
SELECT instr('abc','x'), instr(NULL,'x') IS NULL;
SELECT length(sqlite_source_id())>10;
WITH nums(x) AS (VALUES(2),(1)) SELECT group_concat(x) FROM (SELECT x FROM nums ORDER BY x);
SELECT date(0,'unixepoch');
SELECT (8 NOT IN(1, NULL)) IS NULL;
SELECT trim('baaXab','ab');
SELECT length('张A'), length(CAST('张A' AS BLOB));
SELECT replace('aAa','a','x');
WITH t(k) AS (VALUES(NULL),(2),(1)) SELECT k FROM t ORDER BY k ASC NULLS LAST LIMIT 1;
SELECT julianday('2024-03-01')-julianday('2024-02-28');
SELECT timediff('2024-03-01','2024-02-01')=timediff('2024-04-01','2024-03-01');
'@
$rows=$local|sqlite3 -batch -bail ':memory:'
if($LASTEXITCODE){throw 'SQLite 运行失败'}
Confirm-SampleRows 'SQLite' $rows @('de','0|1','1','1,2','1970-01-01','1','X','2|4','xAx','1','2.0','1')

$postgres=@'
SHOW server_version;
WITH a(k) AS (VALUES (1),(2)), b(k,state) AS (VALUES(1,'done'))
SELECT (SELECT count(*) FROM a LEFT JOIN b USING(k) WHERE state='done'),
       (SELECT count(*) FROM a LEFT JOIN b ON a.k=b.k AND b.state='done');
WITH checks(passed) AS (VALUES (true),(false),(true)) SELECT count(*) FILTER (WHERE passed), count(*) FROM checks;
WITH t(k,at_time,id) AS (VALUES(1,1,4),(1,2,2),(1,2,3)) SELECT DISTINCT ON(k) id FROM t ORDER BY k,at_time DESC,id DESC;
WITH t(score) AS (VALUES(80),(80)) SELECT count(DISTINCT rn) FROM (SELECT row_number() OVER (ORDER BY score) rn FROM t) v;
WITH orders(name,amount) AS (VALUES('a',70),('a',40),('b',10),('b',100))
SELECT name,sum(amount) FROM orders WHERE amount>10 GROUP BY name HAVING sum(amount)>100;
SELECT NULL::int IS NOT DISTINCT FROM NULL::int, 3 IS NOT DISTINCT FROM NULL::int;
WITH points(n) AS (VALUES (3),(3),(1)) SELECT rank() OVER w,dense_rank() OVER w FROM points WINDOW w AS(ORDER BY n DESC) ORDER BY n ASC LIMIT 1;
WITH a(k,amount) AS (VALUES(1,NULL::int),(2,8)) SELECT lag(amount,1,0) OVER w IS NULL FROM a WINDOW w AS(ORDER BY k) ORDER BY k DESC LIMIT 1;
SELECT lag(42,1,0) OVER ();
SELECT split_part('red:blue:green', ':', 2);
SELECT bool_and(x) FROM (VALUES (true),(NULL)) AS items(x);
SELECT bool_and(NULL::boolean) IS NULL;
SELECT 1 BETWEEN 1 AND 3, 2 BETWEEN 3 AND 1, 2 BETWEEN SYMMETRIC 3 AND 1;
'@
Invoke-IsolatedSQL 'PostgreSQL' 'postgres:16-alpine' 'POSTGRES_PASSWORD' '/var/lib/postgresql/data' 'PGPASSWORD=$POSTGRES_PASSWORD psql -X -qAt -v ON_ERROR_STOP=1 -h127.0.0.1 -U postgres postgres' $postgres @('1|2','2|3','3','2','a|110','t|f','3|2','t','0','blue','t','t','t|f|t')

$mysql=@'
SELECT VERSION();
SELECT CONCAT('a',NULL,'b') IS NULL;
SELECT CONCAT_WS(',', 'a', NULL, '', 'b');
SELECT DATEDIFF('2026-01-02 00:00','2026-01-01 23:59');
SELECT JSON_LENGTH('[1,[2,3]]');
SELECT CONCAT_WS('|', IFNULL(NULL,10),IFNULL(0,10));
SELECT SUBSTRING_INDEX('docs.example.test','.',-1);
SELECT CONCAT_WS('|',NULL <=> NULL, 3 <=> NULL);
SELECT AVG(x)=3 FROM (SELECT 1 AS x UNION ALL SELECT NULL UNION ALL SELECT 5) AS marks;
SELECT AVG(NULL) IS NULL;
'@
Invoke-IsolatedSQL 'MySQL' 'docker.m.daocloud.io/library/mysql:8.4.10' 'MYSQL_ROOT_PASSWORD' '/var/lib/mysql' 'MYSQL_PWD=$MYSQL_ROOT_PASSWORD mysql -h127.0.0.1 -N -B -uroot' $mysql @('1','a,,b','1','2','10|0','test','1|0','1','1')
