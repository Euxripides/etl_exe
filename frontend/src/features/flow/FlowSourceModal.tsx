import { UploadOutlined } from '@ant-design/icons';
import { Button, Input, Modal, Select, Upload } from 'antd';
import type { UploadFile } from 'antd';
import { useRef, useState } from 'react';
import type { HistoryItem } from './flowTypes';
import { filterImportFiles } from './flowImportFiles';

export function FlowSourceModal(props: {
  open: boolean;
  loading: boolean;
  uploadFiles: UploadFile[];
  onUploadFilesChange: (files: UploadFile[]) => void;
  onImportData: (files: UploadFile[]) => Promise<boolean>;
  onImportPaths: (filePaths: string[]) => Promise<boolean>;
  historyItems: HistoryItem[];
  selectedHistory?: string;
  onSelectedHistoryChange: (jobId?: string) => void;
  onRefreshHistory: () => void;
  onLoadHistory: (jobId: string) => Promise<void>;
  onClose: () => void;
}) {
  const [pathText, setPathText] = useState('');
  const [pathNames, setPathNames] = useState<string[]>([]);
  const hiddenInputRef = useRef<HTMLInputElement>(null);

  const parsePaths = () => {
    return pathText
      .split('\n')
      .map((s) => s.trim())
      .filter((s) => s.length > 0);
  };

  const handleBrowsePaths = () => {
    hiddenInputRef.current?.click();
  };

  const handleFileInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = e.target.files;
    if (!files || files.length === 0) return;
    const paths = Array.from(files).map((f) => (f as File & { path?: string }).path || f.name);
    setPathNames(paths);
    setPathText(paths.join('\n'));
    e.target.value = '';
  };

  return (
    <Modal
      title="选择来源数据"
      open={props.open}
      onCancel={() => {
        if (!props.loading) props.onClose();
      }}
      footer={null}
      width={820}
      maskClosable={!props.loading}
    >
      <div className="source-modal-grid">
        <div className="source-card">
          <strong>上传文件</strong>
          <span>适合已整理好的资金流向表。</span>
          <div className="source-actions">
            <div className="stacked-actions">
              <Upload
                multiple
                beforeUpload={() => false}
                accept=".xlsx,.csv,.xls"
                fileList={props.uploadFiles}
                showUploadList={false}
                onChange={(event) => props.onUploadFilesChange(filterImportFiles(event.fileList))}
              >
                <Button icon={<UploadOutlined />}>选择文件</Button>
              </Upload>
              <Button
                type="primary"
                loading={props.loading}
                disabled={!props.uploadFiles.length}
                onClick={async () => {
                  const files = [...props.uploadFiles];
                  props.onUploadFilesChange([]);
                  props.onClose();
                  await props.onImportData(files);
                }}
              >
                导入数据
              </Button>
            </div>
            <div className="selected-files">
              {props.uploadFiles.length ? props.uploadFiles.map((file) => <span key={file.uid}>{file.name}</span>) : <span>尚未选择文件</span>}
            </div>
          </div>
        </div>
        <div className="source-card">
          <strong>本地路径</strong>
          <span>输入或粘贴文件绝对路径（每行一个），适合大文件本地导入，跳过上传环节。</span>
          <div className="source-actions">
            <div className="stacked-actions">
              <input
                ref={hiddenInputRef}
                type="file"
                multiple
                accept=".xlsx,.csv,.xls"
                style={{ display: 'none' }}
                onChange={handleFileInputChange}
              />
              <Button icon={<UploadOutlined />} onClick={handleBrowsePaths}>浏览文件</Button>
              <Button
                type="primary"
                loading={props.loading}
                disabled={!pathText.trim()}
                onClick={async () => {
                  const paths = parsePaths();
                  setPathText('');
                  setPathNames([]);
                  props.onClose();
                  await props.onImportPaths(paths);
                }}
              >
                导入数据
              </Button>
            </div>
            <Input.TextArea
              rows={10}
              placeholder={'C:\\data\\交易流水.xlsx\nC:\\data\\账户清单.csv'}
              value={pathText}
              onChange={(e) => setPathText(e.target.value)}
              style={{ fontFamily: 'Consolas, monospace', fontSize: 12 }}
            />
            {pathNames.length > 0 && (
              <div className="selected-files">
                {pathNames.map((name, i) => <span key={i}>{name}</span>)}
              </div>
            )}
          </div>
        </div>
        <div className="source-card">
          <strong>历史数据文件</strong>
          <span>从历史导入结果中选择数据生成图谱。</span>
          <div className="source-actions">
            <div className="stacked-actions">
              <Select
                allowClear
                showSearch
                placeholder="选择历史结果"
                optionFilterProp="label"
                value={props.selectedHistory}
                onDropdownVisibleChange={(open) => open && props.onRefreshHistory()}
                onChange={props.onSelectedHistoryChange}
                options={props.historyItems.map((item) => ({
                  value: item.job_id,
                  label: `${item.name} · ${new Date(item.updated_at * 1000).toLocaleString('zh-CN')}`,
                }))}
              />
              <Button loading={props.loading} disabled={!props.selectedHistory} onClick={() => props.selectedHistory && props.onLoadHistory(props.selectedHistory).then(() => props.onClose())}>
                载入历史图谱
              </Button>
            </div>
          </div>
        </div>
        <div className="format-hint">
          <strong>上传数据格式</strong>
          <span>直接图谱表：付款方账号/付款方/来源主体，收款方账号/收款方/目标主体，交易金额/金额；可选交易时间、收付标志。</span>
        </div>
      </div>
    </Modal>
  );
}
