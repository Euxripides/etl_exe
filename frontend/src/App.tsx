import { useEffect, useState } from 'react';
import {
  ApartmentOutlined,
  UploadOutlined,
} from '@ant-design/icons';
import {
  Alert,
  Button,
  ConfigProvider,
  Input,
  Layout,
  Menu,
  Modal,
  Space,
  message,
  theme,
} from 'antd';
import zhCN from 'antd/locale/zh_CN';
import type { MenuProps } from 'antd';
import { getJson, postForm, postJson } from './api/client';
import type { LicenseStatus } from './types';
import { ImportPage } from './pages/ImportPage';
import { FlowGraphPage } from './pages/FlowGraphPage';

const { Sider, Content } = Layout;

function LicenseActivationModal({
  visible,
  onActivated,
}: {
  visible: boolean;
  onActivated: () => void;
}) {
  const [machineCode, setMachineCode] = useState('');
  const [activationCode, setActivationCode] = useState('');
  const [activating, setActivating] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (visible) {
      getJson<any>('/api/license/status')
        .then((status) => {
          if (status.machineCode) setMachineCode(status.machineCode);
        })
        .catch(() => {});
    }
  }, [visible]);

  const handleActivate = async () => {
    if (!activationCode.trim()) {
      setError('请输入激活码');
      return;
    }
    setActivating(true);
    setError('');
    try {
      const result = await postJson<any>('/api/license/activate', {
        activation_code: activationCode.trim(),
      });
      if (result.ok) {
        message.success('激活成功');
        onActivated();
      } else {
        setError(result.message || '激活失败');
      }
    } catch (e: any) {
      setError(e.message || '激活失败');
    } finally {
      setActivating(false);
    }
  };

  const handleImportFile = async (file: File) => {
    const formData = new FormData();
    formData.append('file', file);
    setActivating(true);
    setError('');
    try {
      const result = await postForm<any>('/api/license/import-activation', formData);
      if (result.ok) {
        message.success('激活成功');
        onActivated();
      } else {
        setError(result.message || '激活失败');
      }
    } catch (e: any) {
      setError(e.message || '激活失败');
    } finally {
      setActivating(false);
    }
  };

  const copyMachineCode = () => {
    navigator.clipboard.writeText(machineCode);
    message.success('机器码已复制');
  };

  return (
    <Modal
      title="软件激活"
      open={visible}
      closable={false}
      maskClosable={false}
      footer={null}
      width={480}
      destroyOnClose
    >
      <div style={{ textAlign: 'center', padding: '16px 0' }}>
        <p style={{ fontSize: 16, marginBottom: 16 }}>当前设备未授权，请输入激活码完成激活。</p>
        <div style={{ background: '#f5f5f5', padding: '12px', borderRadius: 8, marginBottom: 16 }}>
          <div style={{ fontSize: 13, color: '#666', marginBottom: 4 }}>机器码</div>
          <div style={{ fontSize: 18, fontWeight: 'bold', fontFamily: 'monospace', letterSpacing: 2 }}>
            {machineCode || '获取中...'}
          </div>
          <Button size="small" type="link" onClick={copyMachineCode} style={{ marginTop: 4 }}>复制机器码</Button>
        </div>
        <Input
          size="large"
          placeholder="请输入激活码"
          value={activationCode}
          onChange={(e) => setActivationCode(e.target.value)}
          onPressEnter={handleActivate}
          style={{ marginBottom: 12 }}
        />
        <Space style={{ width: '100%', justifyContent: 'center', marginBottom: 12 }}>
          <Button type="primary" size="large" loading={activating} onClick={handleActivate}>激活</Button>
          <Upload
            accept=".act"
            showUploadList={false}
            beforeUpload={(file) => { handleImportFile(file); return false; }}
          >
            <Button size="large">导入激活文件</Button>
          </Upload>
        </Space>
        {error && <Alert type="error" message={error} showIcon style={{ marginBottom: 12 }} />}
        <div style={{ fontSize: 12, color: '#999', lineHeight: 1.6 }}>
          <p>激活码有效期以生成时设置的小时数为准，过期后无法激活。</p>
          <p>激活成功后将绑定当前设备，复制到其他电脑无法使用。</p>
        </div>
      </div>
    </Modal>
  );
}

export function App() {
  const [licensed, setLicensed] = useState(false);
  const [licenseChecked, setLicenseChecked] = useState(false);

  useEffect(() => {
    getJson<LicenseStatus>('/api/license/status')
      .then((status) => {
        if (status.licensed && status.ok) {
          setLicensed(true);
        }
        setLicenseChecked(true);
      })
      .catch(() => {
        setLicenseChecked(true);
      });
  }, []);

  if (!licenseChecked) {
    return (
      <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100vh' }}>
        加载中...
      </div>
    );
  }

  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        algorithm: theme.defaultAlgorithm,
        token: {
          colorPrimary: '#3b5bdb',
          colorInfo: '#3b5bdb',
          borderRadius: 8,
          fontFamily: '"Microsoft YaHei", "PingFang SC", system-ui, sans-serif',
        },
      }}
    >
      {!licensed ? (
        <LicenseActivationModal visible={true} onActivated={() => setLicensed(true)} />
      ) : (
        <MainApp />
      )}
    </ConfigProvider>
  );
}

function Upload(props: {
  accept?: string;
  showUploadList?: boolean;
  beforeUpload?: (file: File) => boolean | void;
  children?: React.ReactNode;
}) {
  return (
    <div>
      <input
        type="file"
        accept={props.accept}
        style={{ display: 'none' }}
        id="license-file-input"
        onChange={(e) => {
          const file = e.target.files?.[0];
          if (file && props.beforeUpload) {
            props.beforeUpload(file);
          }
          e.target.value = '';
        }}
      />
      <label htmlFor="license-file-input" style={{ cursor: 'pointer' }}>
        {props.children}
      </label>
    </div>
  );
}

function MainApp() {
  const [collapsed, setCollapsed] = useState(false);
  const [activeTab, setActiveTab] = useState('import');
  const [sessionId, setSessionId] = useState<string | null>(null);

  const handleMenuClick: MenuProps['onClick'] = (item) => {
    setActiveTab(String(item.key));
  };

  return (
    <Layout className="app-shell">
      <Sider
        width={248}
        collapsedWidth={0}
        collapsible
        collapsed={collapsed}
        onCollapse={setCollapsed}
        className="side"
      >
        <div className="brand">
          <div className="brand-mark">资</div>
          <div>
            <strong>资金数据智能分析平台</strong>
            <span>ETL · Flow Intelligence</span>
          </div>
        </div>
        <Menu
          mode="inline"
          selectedKeys={[activeTab]}
          items={[
            { key: 'import', icon: <UploadOutlined />, label: '数据导入' },
            { key: 'graph', icon: <ApartmentOutlined />, label: '资金流向图' },
          ]}
          onClick={handleMenuClick}
        />
      </Sider>
      <Layout>
        <Content className={`content ${activeTab === 'graph' ? 'content-graph' : ''}`}>
          {activeTab === 'import' && (
            <ImportPage
              onSessionReady={(sid) => {
                setSessionId(sid);
                setActiveTab('graph');
              }}
            />
          )}
          {activeTab === 'graph' && (
            <FlowGraphPage
              sessionId={sessionId}
              onSwitchToImport={() => setActiveTab('import')}
            />
          )}
        </Content>
      </Layout>
    </Layout>
  );
}
