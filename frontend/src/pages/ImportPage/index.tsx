import { useState } from 'react';
import {
  Button,
  DatePicker,
  Select,
  Space,
  Table,
  Tag,
  Upload,
  message,
} from 'antd';
import { UploadOutlined } from '@ant-design/icons';
import type { UploadFile } from 'antd';
import { postForm, postJson } from '../../api/client';
import type { ImportResult } from '../../types';

const MAPPING_ROWS: Array<[string, string]> = [
  ['source_name_column', '交易方户名'],
  ['source_account_column', '交易方账户'],
  ['source_id_column', '交易方身份证号'],
  ['source_label_column', '交易方标签'],
  ['target_card_column', '交易对手账卡号'],
  ['target_name_column', '对手户名'],
  ['target_id_column', '对手身份证号'],
  ['target_label_column', '对手标签'],
  ['serial_column', '交易流水号'],
  ['summary_column', '摘要说明'],
  ['remark_column', '备注'],
  ['amount_column', '交易金额'],
  ['time_column', '交易时间'],
  ['direction_column', '收付标志'],
];

export function ImportPage({ onSessionReady }: { onSessionReady: (sessionId: string) => void }) {
  const [uploadFiles, setUploadFiles] = useState<UploadFile[]>([]);
  const [importing, setImporting] = useState(false);
  const [importResult, setImportResult] = useState<ImportResult | null>(null);
  const [columns, setColumns] = useState<string[]>([]);
  const [mapping, setMapping] = useState<Record<string, string>>({});
  const [mappingModalOpen, setMappingModalOpen] = useState(false);
  const [previewRows, setPreviewRows] = useState<Record<string, unknown>[]>([]);
  const [directionValues, setDirectionValues] = useState<string[]>([]);
  const [dateRange, setDateRange] = useState<any>(null);
  const [building, setBuilding] = useState(false);

  const handleUpload = async () => {
    if (!uploadFiles.length) {
      message.warning('请先选择文件');
      return;
    }
    setImporting(true);
    try {
      const formData = new FormData();
      for (const file of uploadFiles) {
        if (file.originFileObj) {
          formData.append('files', file.originFileObj);
        }
      }
      const result = await postForm<ImportResult>('/api/flow/import', formData);
      setImportResult(result);
      setColumns(result.columns || []);
      setPreviewRows(result.preview || []);

      const autoMapping: Record<string, string> = {};
      const colLower = result.columns.map((c) => c.toLowerCase());
      for (const [key, templateCol] of MAPPING_ROWS) {
        const idx = colLower.indexOf(templateCol.toLowerCase());
        if (idx >= 0) {
          autoMapping[key] = result.columns[idx];
        }
      }
      setMapping(autoMapping);

      message.success(`导入成功: ${result.success_rows} 行成功, ${result.failed_rows} 行失败`);
      setUploadFiles([]);
    } catch (e: any) {
      message.error(e.message || '导入失败');
    } finally {
      setImporting(false);
    }
  };

  const handleBuildGraph = async () => {
    if (!importResult) {
      message.warning('请先导入数据');
      return;
    }
    setBuilding(true);
    try {
      const payload: Record<string, unknown> = {
        session_id: importResult.session_id,
        source_column: mapping.source_name_column || '',
        target_column: mapping.target_name_column || '',
        amount_column: mapping.amount_column || '',
        time_column: mapping.time_column || '',
        direction_column: mapping.direction_column || '',
        source_account_column: mapping.source_account_column || '',
        source_id_column: mapping.source_id_column || '',
        target_card_column: mapping.target_card_column || '',
        target_id_column: mapping.target_id_column || '',
        source_label_column: mapping.source_label_column || '',
        target_label_column: mapping.target_label_column || '',
        serial_column: mapping.serial_column || '',
        summary_column: mapping.summary_column || '',
        remark_column: mapping.remark_column || '',
        direction_values: directionValues,
        start_date: dateRange?.[0]?.format('YYYY-MM-DD HH:mm:ss'),
        end_date: dateRange?.[1]?.format('YYYY-MM-DD HH:mm:ss'),
      };
      const result = await postJson<any>('/api/flow/build', payload);
      message.success(`流向图已生成: ${result.nodes?.length || 0} 节点, ${result.edges?.length || 0} 边`);
      onSessionReady(importResult.session_id);
    } catch (e: any) {
      message.error(e.message || '生成流向图失败');
    } finally {
      setBuilding(false);
    }
  };

  const handleSaveMapping = async () => {
    try {
      await postJson('/api/flow/mapping-rules', { columns, mapping });
      message.success('映射规则已保存');
    } catch (e: any) {
      message.error(e.message || '保存失败');
    }
  };

  return (
    <div className="import-page">
      <h2>数据导入</h2>

      {/* File upload */}
      <div style={{ background: '#fff', borderRadius: 8, padding: 24, marginBottom: 16 }}>
        <Upload.Dragger
          multiple
          accept=".xlsx,.csv,.xls"
          fileList={uploadFiles}
          beforeUpload={(file) => {
            setUploadFiles((prev) => [...prev, file as unknown as UploadFile]);
            return false;
          }}
          onRemove={(file) => {
            setUploadFiles((prev) => prev.filter((f) => f.uid !== file.uid));
          }}
        >
          <p style={{ fontSize: 16, color: '#3b5bdb', marginBottom: 8 }}>
            <UploadOutlined /> 点击或拖拽文件上传
          </p>
          <p style={{ fontSize: 12, color: '#999' }}>支持 .xlsx .csv .xls 格式</p>
        </Upload.Dragger>
        <Button
          type="primary"
          size="large"
          loading={importing}
          disabled={!uploadFiles.length}
          onClick={handleUpload}
          style={{ marginTop: 16 }}
        >
          上传并解析
        </Button>
      </div>

      {/* Field mapping */}
      {columns.length > 0 && (
        <div style={{ background: '#fff', borderRadius: 8, padding: 24, marginBottom: 16 }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
            <h3 style={{ margin: 0 }}>字段映射</h3>
            <Space>
              <Button onClick={handleSaveMapping}>保存规则</Button>
            </Space>
          </div>
          <div className="mapping-grid">
            {MAPPING_ROWS.map(([key, label]) => (
              <div key={key} className="mapping-row">
                <span>{label}</span>
                <Select
                  allowClear
                  showSearch
                  optionFilterProp="label"
                  placeholder={`选择${label}字段`}
                  value={mapping[key] || undefined}
                  onChange={(value) => setMapping((prev) => ({ ...prev, [key]: value || '' }))}
                  options={columns.map((c) => ({ label: c, value: c }))}
                  style={{ flex: 1 }}
                />
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Preview */}
      {previewRows.length > 0 && (
        <div style={{ background: '#fff', borderRadius: 8, padding: 24, marginBottom: 16 }}>
          <h3 style={{ margin: '0 0 12px' }}>数据预览</h3>
          <Table
            size="small"
            rowKey={(_, index) => String(index)}
            dataSource={previewRows.slice(0, 20)}
            columns={columns.map((col) => ({
              title: col,
              dataIndex: col,
              key: col,
              ellipsis: true,
              width: 120,
              render: (value: unknown) =>
                value === null || value === undefined || value === '' ? '-' : String(value),
            }))}
            scroll={{ x: 'max-content' }}
            pagination={false}
          />
        </div>
      )}

      {/* Build controls */}
      {importResult && (
        <div style={{ background: '#fff', borderRadius: 8, padding: 24 }}>
          <h3 style={{ margin: '0 0 12px' }}>构建流向图</h3>
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <div className="combo-filter">
              <span className="combo-label">进出标志</span>
              <Select
                mode="multiple"
                allowClear
                placeholder="进/出"
                value={directionValues}
                onChange={setDirectionValues}
                options={[
                  { label: '进', value: '进' },
                  { label: '出', value: '出' },
                ]}
                style={{ minWidth: 120 }}
              />
            </div>
            <DatePicker.RangePicker
              style={{ width: '100%' }}
              value={dateRange}
              onChange={setDateRange}
              placeholder={['开始时间', '结束时间']}
              showTime={{ format: 'HH:mm:ss' }}
              format="YYYY-MM-DD HH:mm:ss"
            />
            <Button type="primary" size="large" block loading={building} onClick={handleBuildGraph}>
              {building ? '正在生成图...' : '生成流向图'}
            </Button>
          </Space>
        </div>
      )}

      {/* Import summary */}
      {importResult && (
        <div style={{ background: '#f5f7fa', borderRadius: 8, padding: 16, marginTop: 16 }}>
          <Space>
            <Tag color="blue">总行数 {importResult.total_rows}</Tag>
            <Tag color="green">成功 {importResult.success_rows}</Tag>
            {importResult.failed_rows > 0 && <Tag color="red">失败 {importResult.failed_rows}</Tag>}
            {importResult.errors && importResult.errors.length > 0 && (
              <Tag color="orange">错误 {importResult.errors.length} 条</Tag>
            )}
          </Space>
        </div>
      )}
    </div>
  );
}
