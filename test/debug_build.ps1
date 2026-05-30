$ErrorActionPreference='Stop'
$base='http://127.0.0.1:15978'
$csvPath= 'E:\codex\etl_exe\test\test_sample.csv'
# Create a small 5-row sample
$reader=[System.IO.StreamReader]::new('E:\项目\走私\崇左\数据\数据\流水合并\交易明细信息.csv')
$header=$reader.ReadLine()
$lines=@($header)
for($i=0;$i-lt4;$i++){$lines+=$reader.ReadLine()}
$reader.Close()
[System.IO.File]::WriteAllLines($csvPath,$lines)
Write-Host ('Sample CSV created with '+(1+$lines.Count)+' lines')
$boundary='----'+[System.Guid]::NewGuid().ToString('N')
$fileName='test_sample.csv'
$fileBytes=[System.IO.File]::ReadAllBytes($csvPath)
$ms=New-Object System.IO.MemoryStream
$w=New-Object System.IO.StreamWriter($ms)
$crlf="`r`n"
$w.Write('--'+$boundary+$crlf)
$w.Write('Content-Disposition: form-data; name="files"; filename="'+$fileName+'"'+$crlf)
$w.Write('Content-Type: text/csv'+$crlf+$crlf)
$w.Flush()
$ms.Write($fileBytes,0,$fileBytes.Length)
$w.Write($crlf+'--'+$boundary+'--'+$crlf)
$w.Flush()
$body=$ms.ToArray()
$w.Dispose();$ms.Dispose()
$r=Invoke-WebRequest -Uri ($base+'/api/flow/import') -Method POST -Body $body -ContentType ('multipart/form-data; boundary='+$boundary) -UseBasicParsing -TimeoutSec 120
$i=$r.Content|ConvertFrom-Json
$sid=$i.session_id
Write-Host ('session_id: '+$sid+' rows: '+$i.rows+' cols: '+$i.columns.Count)
Write-Host '=== All column names and first row values ==='
$sample=$i.sample[0]
foreach($prop in $i.sample[0].PSObject.Properties){
  $val=$prop.Value
  if($val.Length-gt60){$val=$val.Substring(0,60)+'...'}
  $bytes=[System.Text.Encoding]::UTF8.GetBytes($prop.Name)
  Write-Host ('  col('+$bytes.Length+'b): "'+$prop.Name+'" = "'+$val+'"')
}
Write-Host '=== Trying build with exact column names from sample ==='
$colMap=@{}
foreach($prop in $sample.PSObject.Properties){
  $colMap[$prop.Name]=$prop.Name
}
# Try to find columns that match standard names
$allNames=@()
foreach($prop in $sample.PSObject.Properties){$allNames+=$prop.Name}
# Write names to a file so we can examine them later
$allNames|Out-File -FilePath 'E:\codex\etl_exe\test\column_names.txt' -Encoding utf8
Write-Host ('Column names written to column_names.txt ('+$allNames.Count+' columns)')
