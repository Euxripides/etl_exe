$ErrorActionPreference='Stop'
$base='http://127.0.0.1:15978'
$sid='60619dfd-30a'
$timings=@{}

function T($n,$b){$sw=[System.Diagnostics.Stopwatch]::StartNew();$r=&$b;$sw.Stop();$timings[$n]=$sw.Elapsed.TotalSeconds;Write-Host ("[$($sw.Elapsed.TotalSeconds.ToString('F3'))s] $n");return $r}
function Post($p,$j){$r=Invoke-WebRequest -Uri ($base+$p) -Method POST -Body $j -ContentType 'application/json; charset=utf-8' -UseBasicParsing -TimeoutSec 120;return ($r.Content|ConvertFrom-Json)}

# All payloads as base64 to avoid encoding issues
$p_dir = [System.Text.Encoding]::UTF8.GetBytes('{"session_id":"60619dfd-30a","column":"收付标志"}')
$dc=T 'direction-check' { Post '/api/flow/direction-check' $p_dir }
Write-Host ('unknown values: '+$dc.unknown_values.Count)

$p_val1 = [System.Text.Encoding]::UTF8.GetBytes('{"session_id":"60619dfd-30a","column":"对手户名","search":"","limit":5}')
$fv=T 'values(payee)' { Post '/api/flow/values' $p_val1 }
Write-Host 'Top payees:' + $fv.values.Count

$p_val2 = [System.Text.Encoding]::UTF8.GetBytes('{"session_id":"60619dfd-30a","column":"交易户名","search":"","limit":5}')
$fv2=T 'values(payer)' { Post '/api/flow/values' $p_val2 }
Write-Host 'Top payers:' + $fv2.values.Count

$p_build = [System.Text.Encoding]::UTF8.GetBytes('{"session_id":"60619dfd-30a","source_column":"交易户名","source_account_column":"交易卡号","source_name_column":"交易户名","target_column":"对手户名","target_card_column":"交易对手账卡号","target_name_column":"对手户名","amount_column":"交易金额","time_column":"交易时间","direction_column":"收付标志","serial_column":"交易流水号","summary_column":"摘要说明","remark_column":"备注","directions":["进","出"],"max_edges":600,"source_filters":[],"target_filters":[],"detail_filters":[],"start_date":"","end_date":""}')
$build=T 'flow/build' { Post '/api/flow/build' $p_build }
Write-Host ('nodes='+$build.nodes.Count+' edges='+$build.edges.Count+' rows='+$build.rows)
Write-Host ('in='+$build.summary.in_count+' out='+$build.summary.out_count+' total='+$build.summary.total_amount)
$build.nodes|Sort-Object amount_out -Descending|Select-Object -First 5|%{Write-Host ('  '+$_.label+' out='+$_.amount_out)}
$build.edges|Sort-Object amount -Descending|Select-Object -First 3|%{Write-Host ('  '+$_.source+'->'+$_.target+' amt='+$_.amount)}

Write-Host '=== Summary ==='
Write-Host ('total_time: '+(($timings.Values|Measure-Object -Sum).Sum).ToString('F3')+'s')
Write-Host ('out_match: '+($build.summary.out_count -eq 32327))
Write-Host ('in_match: '+($build.summary.in_count -eq 9356))