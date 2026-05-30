import { useEffect, useMemo, useState } from "react";
import {
  Button,
  ConfigProvider,
  Input,
  Layout,
  message,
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

const { Text, Paragraph } = Typography;

dayjs.locale("zh-cn");

export function App() {
  const [licensed, setLicensed] = useState<boolean | null>(null);
  const [machineCode, setMachineCode] = useState("");
  const [activationCode, setActivationCode] = useState("");
  const [activating, setActivating] = useState(false);

  useEffect(() => {
    getJson<{ licensed: boolean; machineCode?: string }>("/api/license/status", "检查授权状态失败")
      .then(({ payload }) => {
        setLicensed(payload.licensed);
        setMachineCode(payload.machineCode || "");
      })
      .catch(() => setLicensed(false));
  }, []);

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
        message.success("激活成功");
        setLicensed(true);
      } else {
        message.error(payload.message || "激活失败");
      }
    } catch (e: any) {
      message.error(e.message || "激活失败");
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
        message.success("激活成功");
        setLicensed(true);
      } else {
        message.error(data.detail || "激活失败");
      }
    } catch {
      message.error("激活文件导入失败");
    }
  }

  if (licensed === null) {
    return <div style={{ display: "flex", justifyContent: "center", alignItems: "center", height: "100vh" }}>加载中...</div>;
  }

  if (!licensed) {
    return (
      <ConfigProvider locale={zhCN}>
        <div style={{ display: "flex", justifyContent: "center", alignItems: "center", height: "100vh", background: "#f0f2f5" }}>
          <div style={{ background: "#fff", padding: 40, borderRadius: 8, boxShadow: "0 2px 8px rgba(0,0,0,0.1)", width: 420 }}>
            <h2 style={{ textAlign: "center", marginBottom: 24 }}>激活</h2>
            {machineCode && (
              <div style={{ marginBottom: 16 }}>
                <Text type="secondary">机器码：</Text>
                <Paragraph copyable code style={{ fontSize: 12 }}>{machineCode}</Paragraph>
              </div>
            )}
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
          onOpenMapping={() => modals.setMappingModalOpen(true)}
          onBuildFilteredGraph={flowOps.buildFilteredGraph}
          onLoadHistory={flowOps.loadHistoryGraph}
          selectedNode={flowOps.selectedNode}
          onCloseNodeDetail={() => flowOps.setSelectedNode(null)}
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
      </Layout>
    </ConfigProvider>
  );
}
