import { useEffect, useMemo, useState } from "react";
import {
  Button,
  ConfigProvider,
  Input,
  Layout,
  message,
  Modal,
  Typography,
  Upload,
} from "antd";
import zhCN from "antd/locale/zh_CN";
import dayjs from "dayjs";
import "dayjs/locale/zh-cn";
import { FlowPanel } from "./features/flow/FlowPanel";
import { FlowMappingModal } from "./features/flow/FlowMappingModal";
import type { TransferStatus } from "./features/flow/flowTypes";
import { detectNetworkMode } from "./features/upload/uploadApi";
import { useFlowOperations } from "./hooks/useFlowOperations";
import { useFlowModals } from "./hooks/useFlowModals";
import { getJson, postJson } from "./api/client";
import { BackendStatus } from "./components/BackendStatus";

const { Text, Paragraph } = Typography;

dayjs.locale("zh-cn");

export function App() {
  const [licensed, setLicensed] = useState<boolean | null>(null);
  const [machineCode, setMachineCode] = useState("");
  const [statusReason, setStatusReason] = useState("");
  const [matchScore, setMatchScore] = useState(0);
  const [maxMatchScore, setMaxMatchScore] = useState(0);
  const [activationCode, setActivationCode] = useState("");
  const [activating, setActivating] = useState(false);

  const [generatingMC, setGeneratingMC] = useState(false);
  const [showExpiredModal, setShowExpiredModal] = useState(false);

  async function fetchStatus(silent = false) {
    if (!silent) setGeneratingMC(true);
    try {
      const { payload } = await getJson<{ licensed: boolean; machineCode?: string; reason?: string; matchScore?: number; maxScore?: number }>("/api/license/status", "检查授权状态失败");
      setLicensed(payload.licensed);
      setMachineCode(payload.machineCode || "");
      setStatusReason(payload.reason || "");
      setMatchScore(payload.matchScore ?? 0);
      setMaxMatchScore(payload.maxScore ?? 14);
      if (!payload.licensed && payload.reason === "LICENSE_EXPIRED") {
        setShowExpiredModal(true);
      }
    } catch {
      if (!silent) setLicensed(false);
    } finally {
      if (!silent) setGeneratingMC(false);
    }
  }

  useEffect(() => {
    fetchStatus();
    const timer = setInterval(() => fetchStatus(true), 3600000);
    return () => clearInterval(timer);
  }, []);

  async function finishActivation() {
    message.success("激活成功");
    setActivationCode("");
    setShowExpiredModal(false);
    setLicensed(true);
    window.history.replaceState(null, "", "/");
    await fetchStatus(true);
  }

  async function isCurrentlyLicensed() {
    try {
      const { payload } = await getJson<{ licensed: boolean }>("/api/license/status", "检查授权状态失败");
      return payload.licensed === true;
    } catch {
      return false;
    }
  }

  async function handleActivate() {
    if (!activationCode.trim()) {
      message.error("请输入激活码");
      return;
    }
    setActivating(true);
    try {
      const { response, payload } = await postJson<{ ok: boolean; message?: string }>(
        "/api/license/activate", { activation_code: activationCode.trim() }, "激活失败",
      );
      if (response.ok && payload.ok) {
        await finishActivation();
      } else {
        if (await isCurrentlyLicensed()) {
          await finishActivation();
        } else {
          message.error(payload.message || "激活失败");
        }
      }
    } catch (e: any) {
      if (await isCurrentlyLicensed()) {
        await finishActivation();
      } else {
        message.error(e.message || "激活失败");
      }
    } finally {
      setActivating(false);
    }
  }

  async function handleImportActivation(file: File) {
    const form = new FormData();
    form.append("file", file);
    try {
      const resp = await fetch("/api/license/import-activation", { method: "POST", body: form });
      const data = await resp.json();
      if (resp.ok && data.ok) {
        await finishActivation();
      } else {
        if (await isCurrentlyLicensed()) {
          await finishActivation();
        } else {
          message.error(data.detail || "激活失败");
        }
      }
    } catch {
      if (await isCurrentlyLicensed()) {
        await finishActivation();
      } else {
        message.error("激活文件导入失败");
      }
    }
  }

  if (licensed === null) {
    return <div style={{ display: "flex", justifyContent: "center", alignItems: "center", height: "100vh" }}>加载中...</div>;
  }

  if (!licensed) {
    const isMachineMismatch = statusReason === "MACHINE_MISMATCH";
    const isTimeAnomaly = statusReason === "TIME_ANOMALY";
    const threshold = Math.max(1, Math.ceil(maxMatchScore * 0.3));
    const isBlockedMismatch = isMachineMismatch && matchScore < threshold;
    const isPartialMismatch = isMachineMismatch && matchScore >= threshold;
    return (
      <ConfigProvider locale={zhCN}>
        <div style={{ display: "flex", justifyContent: "center", alignItems: "center", height: "100vh", background: "#f0f2f5" }}>
          <div style={{ background: "#fff", padding: 40, borderRadius: 8, boxShadow: "0 2px 8px rgba(0,0,0,0.1)", width: 420 }}>
            <h2 style={{ textAlign: "center", marginBottom: 24 }}>激活</h2>
            {isBlockedMismatch && (
              <>
                <div style={{ marginBottom: 16 }}>
                  <Text type="secondary">机器码：</Text>
                  <Paragraph copyable code style={{ fontSize: 12, marginBottom: 4 }}>{machineCode || "加载中..."}</Paragraph>
                  <Button size="small" loading={generatingMC} onClick={() => fetchStatus()}>生成机器码</Button>
                </div>
                <Modal
                  title="设备不匹配"
                  open={true}
                  closable={false}
                  footer={[
                    <Button key="ok" type="primary" danger onClick={() => window.close()}>
                      确定
                    </Button>,
                  ]}
                >
                  <p>当前设备与授权设备不匹配（匹配度 {matchScore}/{maxMatchScore}，过低）。</p>
                  <p>请使用上方机器码重新获取激活码，或联系管理员。</p>
                  <p>点击"确定"将退出程序。</p>
                </Modal>
              </>
            )}
            {!isBlockedMismatch && (
              <>
                {isPartialMismatch && (
                  <div style={{ marginBottom: 12, padding: "8px 12px", background: "#fff7e6", border: "1px solid #ffd591", borderRadius: 6, fontSize: 13, color: "#ad6800" }}>
                    运行环境已更换，请复制下方机器码重新获取激活码后激活。
                  </div>
                )}
                {isTimeAnomaly && (
                  <div style={{ marginBottom: 12, padding: "8px 12px", background: "#fff1f0", border: "1px solid #ffa39e", borderRadius: 6, fontSize: 13, color: "#a8071a" }}>
                    系统时间异常，请将系统时间调整为正确时间后重新激活。
                  </div>
                )}
                <div style={{ marginBottom: 16 }}>
                  <Text type="secondary">机器码：</Text>
                  <Paragraph copyable code style={{ fontSize: 12, marginBottom: 4 }}>{machineCode || "加载中..."}</Paragraph>
                  <Button size="small" loading={generatingMC} onClick={() => fetchStatus()}>生成机器码</Button>
                </div>
                <Input.Password
                  placeholder="输入激活码"
                  value={activationCode}
                  onChange={(e) => setActivationCode(e.target.value)}
                  onPressEnter={handleActivate}
                  style={{ marginBottom: 12 }}
                />
                <Button type="primary" block loading={activating} onClick={handleActivate} style={{ marginBottom: 12 }}>
                  激活
                </Button>
                <Upload accept=".lic,.key,.txt" showUploadList={false} beforeUpload={(file) => { handleImportActivation(file); return false; }}>
                  <Button block>导入激活文件</Button>
                </Upload>
                <Modal
                  title="授权已过期"
                  open={showExpiredModal}
                  closable={false}
                  footer={[
                    <Button key="ok" type="primary" onClick={() => setShowExpiredModal(false)}>
                      确定
                    </Button>,
                  ]}
                >
                  <p>您的授权已过期，请重新输入授权码进行激活。</p>
                </Modal>
              </>
            )}
          </div>
        </div>
      </ConfigProvider>
    );
  }

  return <MainApp />;
}

function MainApp() {
  const networkMode = useMemo(() => detectNetworkMode(), []);

  const modals = useFlowModals();
  const flowOps = useFlowOperations({
    networkMode,
    updateTransferStatus: () => {},
    setMappingModalOpen: modals.setMappingModalOpen,
  });

  const handleSaveMapping = async (mapping: any) => {
    try {
      await flowOps.saveFlowMappingRule(mapping);
      return true;
    } catch {
      return false;
    }
  };

  return (
    <ConfigProvider locale={zhCN}>
      <Layout style={{ height: "100vh" }}>
        <FlowPanel
          nodes={flowOps.nodes}
          edges={flowOps.edges}
          meta={flowOps.flowMeta}
          graphLayers={flowOps.graphLayers}
          importedDataset={flowOps.importedDataset}
          fieldMapping={flowOps.fieldMapping}
          buildStatus={flowOps.flowBuildStatus}
          loading={flowOps.flowLoading}
          onNodesChange={flowOps.onNodesChange}
          onEdgesChange={flowOps.onEdgesChange}
          onUpdateEdgeText={flowOps.updateEdgeText}
          onUpdateEdges={flowOps.updateEdges}
          onDeleteEdges={flowOps.deleteEdges}
          onDeleteLayer={flowOps.deleteGraphLayer}
          onMoveLayer={flowOps.moveGraphLayer}
          onConnect={flowOps.onConnect}
          onNodeClick={(_, node) => flowOps.setSelectedNode(node)}
          onAddNode={flowOps.addManualNode}
          onUploadGraph={flowOps.uploadFlowGraph}
          onImportData={flowOps.importFlowData}
          onImportPaths={flowOps.importFlowDataFromPaths}
          onOpenMapping={() => modals.setMappingModalOpen(true)}
          onBuildFilteredGraph={flowOps.buildFilteredGraph}
          onLoadHistory={flowOps.loadHistoryGraph}
          selectedNode={flowOps.selectedNode}
          onCloseNodeDetail={() => flowOps.setSelectedNode(null)}
          tagInput={flowOps.tagInput}
          onTagInputChange={flowOps.setTagInput}
          onSaveTag={flowOps.saveTag}
          featureInput={flowOps.featureInput}
          onFeatureInputChange={flowOps.setFeatureInput}
          onSaveFeature={flowOps.saveFeature}
          onDeleteFeature={flowOps.deleteFeature}
          onDeleteSelectedNode={flowOps.deleteSelectedNode}
          onChangeSelectedNodeKind={flowOps.changeSelectedNodeKind}
          nodeConnectionForm={flowOps.nodeConnectionForm}
          nodeOutgoingEnabled={flowOps.nodeOutgoingEnabled}
          nodeIncomingEnabled={flowOps.nodeIncomingEnabled}
          onCreateSelectedNodeConnections={flowOps.createSelectedNodeConnections}
          addNodeOpen={flowOps.addNodeOpen}
          onCloseAddNode={() => flowOps.setAddNodeOpen(false)}
          directionRulePending={flowOps.directionRulePending}
          directionRuleValues={flowOps.directionRuleValues}
          onConfirmDirectionRules={flowOps.confirmDirectionRules}
          onCloseDirectionRule={() => { flowOps.setDirectionRulePending(null); flowOps.setDirectionRuleValues({} as any); }}
          importProgress={flowOps.flowImportProgress}
        />
        <FlowMappingModal
          open={modals.mappingModalOpen}
          columns={flowOps.importedDataset?.columns ?? []}
          mapping={flowOps.fieldMapping}
          onChange={flowOps.setFieldMapping}
          onSave={handleSaveMapping}
          onClose={() => modals.setMappingModalOpen(false)}
        />
        <BackendStatus />
      </Layout>
    </ConfigProvider>
  );
}
