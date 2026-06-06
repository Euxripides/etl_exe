import type { FormInstance, MenuProps, UploadFile } from "antd";

import { Button, Checkbox, Drawer, Form, Input, InputNumber, Progress, Select, Space, Tabs, Tag } from "antd";
import { DeleteOutlined, LinkOutlined, PlusOutlined, TagsOutlined } from "@ant-design/icons";
import message from "antd/es/message";

import {
  type Edge,
  type Node,
  type OnConnect,
  type OnEdgesChange,
  type OnNodesChange,
} from "@xyflow/react";

import { FlowGraphWorkspace } from "./FlowGraphWorkspace";

import { FlowSourceModal } from "./FlowSourceModal";
import { FlowStyleToolbar } from "./FlowStyleToolbar";
import { FlowAddNodeModal } from "./FlowAddNodeModal";
import { FlowDirectionRuleModal } from "./FlowDirectionRuleModal";
import { buildSubjectDetailStats } from "./flowSubject";

  import {
    ENTITY_KIND_OPTIONS,
    type EntityKind,
    EdgePatch,
    FlowBuildStatus,
    FlowFieldMapping,
    FlowImportProgress,
    GraphLayer,
    ImportedDataset,
    type NodeConnectionFormValues,
    SubjectDetailStats,
  } from "./flowTypes";

import { useFlowFilters } from "./useFlowFilters";

import { useFlowPanelState } from "./useFlowPanelState";

export function FlowPanel(props: {

  nodes: Node[];

  edges: Edge[];

  meta: Record<string, unknown>;

  graphLayers: GraphLayer[];

  importedDataset: ImportedDataset | null;

  fieldMapping: FlowFieldMapping;

  buildStatus: FlowBuildStatus;

  loading: boolean;

  onNodesChange: OnNodesChange;

  onEdgesChange: OnEdgesChange;

  onUpdateEdgeText: (edgeId: string, text: string) => void;

  onUpdateEdges: (edgeIds: string[], patch: EdgePatch) => void;

  onDeleteEdges: (edgeIds: string[]) => void;

  onDeleteLayer: (layerId: string) => void;

  onMoveLayer: (layerId: string, deltaX: number, deltaY: number, excludeNodeId?: string) => void;

  onConnect: OnConnect;

  onNodeClick: (event: React.MouseEvent, node: Node) => void;

  onAddNode: () => void;

  onUploadGraph: (files: UploadFile[]) => Promise<void>;

  onImportData: (files: UploadFile[]) => Promise<boolean>;

  onImportPaths: (filePaths: string[]) => Promise<boolean>;

  onOpenMapping: () => void;

  onBuildFilteredGraph: (values: Record<string, unknown> & { source_column?: string; target_column?: string; amount_column?: string; time_column?: string; direction_column?: string }) => Promise<void>;

  onLoadHistory: (jobId: string) => Promise<void>;

  selectedNode: Node | null;
  onCloseNodeDetail: () => void;
  tagInput: string;
  onTagInputChange: (value: string) => void;
  onSaveTag: () => void;
  featureInput: string;
  onFeatureInputChange: (value: string) => void;
  onSaveFeature: () => void;
  onDeleteFeature: (feature: string) => void;
  onDeleteSelectedNode: () => void;
  onChangeSelectedNodeKind: (kind: EntityKind) => void;
  nodeConnectionForm: FormInstance<NodeConnectionFormValues>;
  nodeOutgoingEnabled?: boolean;
  nodeIncomingEnabled?: boolean;
  onCreateSelectedNodeConnections: (values: NodeConnectionFormValues) => void;
  addNodeOpen: boolean;
  onCloseAddNode: () => void;
  directionRulePending: any;
  directionRuleValues: Record<string, '进'|'出'>;
  onConfirmDirectionRules: () => void;
  onCloseDirectionRule: () => void;

  importProgress: FlowImportProgress;

}) {

  const {

    sourceFilters,

    targetFilters,

    detailFilters,

    amountColumn,

    timeColumn,

    directionColumn,

    directionValues,

    setDirectionValues,

    sourceValueOptionsByField,

    targetValueOptionsByField,

    detailValueOptionsByField,

    sourceLabelValues,

    setSourceLabelValues,

    targetLabelValues,

    setTargetLabelValues,

    sourceLabelOptions,

    targetLabelOptions,

    dateRange,

    setDateRange,

    appendGraph,

    setAppendGraph,

    datasetSessionId,

    effectiveMapping,

    sourceLabelColumn,

    targetLabelColumn,

    importedColumnOptions,

    filterPayload,

    addSourceFilter,

    removeSourceFilter,

    updateSourceFilterValues,

    loadSourceFilterValues,

    addTargetFilter,

    removeTargetFilter,

    updateTargetFilterValues,

    loadTargetFilterValues,

    addDetailFilter,

    removeDetailFilter,

    updateDetailFilterValues,
    updateDetailFilterMatchMode,

    loadDetailFilterValues,

    loadFieldValues,
    setSourceLabelOptions,
    setTargetLabelOptions,


  } = useFlowFilters(props.importedDataset, props.fieldMapping);



  const {

    subjectIds,

    focusSubjectIds,

    edgeLabelMode,

    setEdgeLabelMode,

    timeWindow,

    setTimeWindow,

    renderLimit,

    setRenderLimit,

    minAmount,

    setMinAmount,

    pathSource,

    setPathSource,

    pathTarget,

    setPathTarget,

    uploadFiles,

    setUploadFiles,

    historyItems,

    setHistoryItems,

    selectedHistory,

    setSelectedHistory,

    sourceModalOpen,

    setSourceModalOpen,

    inspectorOpen,

    setInspectorOpen,

    lineType,

    setLineType,

    arrowMode,

    setArrowMode,

    lineColor,

    setLineColor,

    lineWidth,

    setLineWidth,

    optimizeAnchors,

    setOptimizeAnchors,

    selectedEdgeIds,

    setSelectedEdgeIds,

    edgeDetailOpen,

    edgeDetailLoading,

    edgeDetail,

    edgeDetailSearch,

    setEdgeDetailSearch,

    selectedGraphLayerIds,

    setSelectedGraphLayerIds,

    graphLayerPanelCollapsed,

    setGraphLayerPanelCollapsed,

    toolbarCollapsed,

    setToolbarCollapsed,

    miniMapCollapsed,

    setMiniMapCollapsed,

    subjectMultiSelect,

    setSubjectMultiSelect,

    nodesDraggable,

    setNodesDraggable,

    dataPenetrationEnabled,

    setDataPenetrationEnabled,

    reactFlowInstance,

    setReactFlowInstance,

    flowCanvasRef,

    maxAmount,

    subjectOptions,

    nodeLabels,

    pathResult,

    visibleGraph,

    relationshipRows,

    subjectStats,

    visibleTotal,

    strongest,

    insightItems,

    selectedEdges,

    totalEdges,

    totalNodes,

    isTruncated,

    exportMenuItems,

    refreshHistory,

    exportCurrentGraph,

    handleEdgeClick,

    handleNodeClick,

    updateSelectedEdges,

    deleteSelectedEdges,

    toggleGraphLayerSelection,

    handleNodeDragStart,

    handleNodeDrag,

    centerGraphLayer,

    deleteGraphLayerFromPanel,

    openEdgeDetail,

    recalculateEdgeByDate,
    layerDragRef,
    setEdgeDetailOpen,

  } = useFlowPanelState({

    nodes: props.nodes,

    edges: props.edges,

    meta: props.meta,

    graphLayers: props.graphLayers,

    onNodeClick: props.onNodeClick,

    onUpdateEdges: props.onUpdateEdges,

    onDeleteEdges: props.onDeleteEdges,

    onMoveLayer: props.onMoveLayer,

    onDeleteLayer: props.onDeleteLayer,

  });

  const selectedSubjectStats = props.selectedNode
    ? ((props.selectedNode.data?.visibleSubjectStats as SubjectDetailStats | undefined) ?? buildSubjectDetailStats(props.selectedNode, visibleGraph.edges))
    : null;
  const subjectConnectionOptions = props.selectedNode ? buildSubjectConnectionOptions(props.nodes, props.selectedNode) : [];



    return (
    <>
      {props.importProgress.visible && (
        <div style={{ padding: '4px 12px', background: '#f0f2f5', borderBottom: '1px solid #d9d9d9' }}>
          <Progress percent={props.importProgress.percent} status={props.importProgress.status} size="small" />
          <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12, color: '#666' }}>
            <span>{props.importProgress.text}</span>
            {props.importProgress.phase === 'parse' && props.importProgress.rowsParsed != null && (
              <span>
                {props.importProgress.rowsParsed?.toLocaleString()}
                {props.importProgress.rowsTotal ? ` / ~${props.importProgress.rowsTotal?.toLocaleString()} 行` : ' 行'}
                {props.importProgress.etaMs != null && props.importProgress.etaMs > 0
                  ? ` | 预估剩余 ${Math.ceil(props.importProgress.etaMs / 1000)}秒`
                  : ''}
              </span>
            )}
          </div>
        </div>
      )}
      <section className="flow-settings-bar">
        <FlowStyleToolbar
          collapsed={false}
          onCollapsedChange={setToolbarCollapsed}
          edgeLabelMode={edgeLabelMode}
          onEdgeLabelModeChange={setEdgeLabelMode}
          lineType={lineType}
          onLineTypeChange={setLineType}
          arrowMode={arrowMode}
          onArrowModeChange={setArrowMode}
          optimizeAnchors={optimizeAnchors}
          onOptimizeAnchorsChange={setOptimizeAnchors}
          lineColor={lineColor}
          onLineColorChange={setLineColor}
          lineWidth={lineWidth}
          onLineWidthChange={setLineWidth}
          timeWindow={timeWindow}
          onTimeWindowChange={setTimeWindow}
          renderLimit={renderLimit}
          onRenderLimitChange={setRenderLimit}
          subjectMultiSelect={subjectMultiSelect}
          onSubjectMultiSelectChange={setSubjectMultiSelect}
          dataPenetrationEnabled={dataPenetrationEnabled}
          onDataPenetrationEnabledChange={setDataPenetrationEnabled}
        />
      </section>
      <FlowGraphWorkspace
        inspectorOpen={inspectorOpen}
        onInspectorOpenChange={setInspectorOpen}
        nodes={props.nodes}
        edges={props.edges}
        graphLayers={props.graphLayers}
        meta={props.meta}
        onNodesChange={props.onNodesChange}
        onEdgesChange={props.onEdgesChange}
        onConnect={props.onConnect}
        onNodeClick={handleNodeClick}
        onAddNode={props.onAddNode}
        visibleGraph={visibleGraph}
        selectedEdges={selectedEdges}
        edgeLabelMode={edgeLabelMode}
        onEdgeLabelModeChange={setEdgeLabelMode}
        lineType={lineType}
        onLineTypeChange={setLineType}
        arrowMode={arrowMode}
        onArrowModeChange={setArrowMode}
        optimizeAnchors={optimizeAnchors}
        onOptimizeAnchorsChange={setOptimizeAnchors}
        lineColor={lineColor}
        onLineColorChange={setLineColor}
        lineWidth={lineWidth}
        onLineWidthChange={setLineWidth}
        timeWindow={timeWindow}
        onTimeWindowChange={setTimeWindow}
        renderLimit={renderLimit}
        onRenderLimitChange={setRenderLimit}
        subjectMultiSelect={subjectMultiSelect}
        nodesDraggable={nodesDraggable}
        onNodesDraggableChange={setNodesDraggable}
        toolbarCollapsed={toolbarCollapsed}
        onToolbarCollapsedChange={setToolbarCollapsed}
        miniMapCollapsed={miniMapCollapsed}
        onMiniMapCollapsedChange={setMiniMapCollapsed}
        graphLayerPanelCollapsed={graphLayerPanelCollapsed}
        onGraphLayerPanelCollapsedChange={setGraphLayerPanelCollapsed}
        selectedGraphLayerIds={selectedGraphLayerIds}
        onToggleGraphLayerSelection={toggleGraphLayerSelection}
        onSelectedGraphLayerIdsChange={setSelectedGraphLayerIds}
        onCenterGraphLayer={centerGraphLayer}
        onDeleteGraphLayerFromPanel={deleteGraphLayerFromPanel}
        selectedEdgeIds={selectedEdgeIds}
        onSelectedEdgeIdsChange={setSelectedEdgeIds}
        edgeDetailOpen={edgeDetailOpen}
        onEdgeDetailOpenChange={setEdgeDetailOpen}
        edgeDetail={edgeDetail}
        edgeDetailLoading={edgeDetailLoading}
        edgeDetailSearch={edgeDetailSearch}
        onEdgeDetailSearchChange={setEdgeDetailSearch}
        onUpdateEdges={props.onUpdateEdges}
        onDeleteEdges={props.onDeleteEdges}
        onUpdateSelectedEdges={updateSelectedEdges}
        onDeleteSelectedEdges={deleteSelectedEdges}
        onOpenEdgeDetail={openEdgeDetail}
        onRecalculateEdgeByDate={recalculateEdgeByDate}
        onEdgeClick={handleEdgeClick}
        onNodeDragStart={handleNodeDragStart}
        onNodeDrag={handleNodeDrag}
        exportMenuItems={exportMenuItems}
        onExportGraph={exportCurrentGraph}
        reactFlowInstance={reactFlowInstance}
        onReactFlowInit={setReactFlowInstance}
        flowCanvasRef={flowCanvasRef}
        onDeleteLayer={props.onDeleteLayer}
        onMoveLayer={props.onMoveLayer}
        importedDataset={props.importedDataset}
        totalNodes={totalNodes}
        onSelectSource={() => setSourceModalOpen(true)}
        onOpenMapping={props.onOpenMapping}
        datasetSessionId={datasetSessionId}
        columns={props.importedDataset?.columns ?? []}
        effectiveMapping={effectiveMapping}
        sourceFilters={sourceFilters}
        sourceValueOptionsByField={sourceValueOptionsByField}
        onAddSourceFilter={addSourceFilter}
        onLoadSourceFilterValues={loadSourceFilterValues}
        onUpdateSourceFilterValues={updateSourceFilterValues}
        onRemoveSourceFilter={removeSourceFilter}
        targetFilters={targetFilters}
        targetValueOptionsByField={targetValueOptionsByField}
        onAddTargetFilter={addTargetFilter}
        onLoadTargetFilterValues={loadTargetFilterValues}
        onUpdateTargetFilterValues={updateTargetFilterValues}
        onRemoveTargetFilter={removeTargetFilter}
        detailFilters={detailFilters}
        detailValueOptionsByField={detailValueOptionsByField}
        onAddDetailFilter={addDetailFilter}
        onLoadDetailFilterValues={loadDetailFilterValues}
        onUpdateDetailFilterValues={updateDetailFilterValues}
        onUpdateDetailFilterMatchMode={updateDetailFilterMatchMode}
        onRemoveDetailFilter={removeDetailFilter}
        directionValues={directionValues}
        onDirectionValuesChange={setDirectionValues}
        dateRange={dateRange}
        onDateRangeChange={setDateRange}
        appendGraph={appendGraph}
        onAppendGraphChange={setAppendGraph}
        loading={props.loading}
        filterPayload={filterPayload}
        buildStatus={props.buildStatus}
        onBuildFilteredGraph={props.onBuildFilteredGraph}
        sourceLabelColumn={sourceLabelColumn}
        sourceLabelValues={sourceLabelValues}
        sourceLabelOptions={sourceLabelOptions}
        onLoadSourceLabelValues={(search) => sourceLabelColumn && loadFieldValues(sourceLabelColumn, setSourceLabelOptions, search)}
        onSourceLabelValuesChange={setSourceLabelValues}
        targetLabelColumn={targetLabelColumn}
        targetLabelValues={targetLabelValues}
        targetLabelOptions={targetLabelOptions}
        onLoadTargetLabelValues={(search) => targetLabelColumn && loadFieldValues(targetLabelColumn, setTargetLabelOptions, search)}
        onTargetLabelValuesChange={setTargetLabelValues}
        subjectIds={subjectIds}
        subjectOptions={subjectOptions}
        onSubjectIdsChange={focusSubjectIds}
        minAmount={minAmount}
        maxAmount={maxAmount}
        onMinAmountChange={setMinAmount}
        pathSource={pathSource}
        pathTarget={pathTarget}
        pathResult={pathResult}
        onPathSourceChange={setPathSource}
        onPathTargetChange={setPathTarget}
        nodeLabels={nodeLabels}
        visibleTotal={visibleTotal}
        strongest={strongest}
        relationshipRows={relationshipRows}
        insightItems={insightItems}
        subjectStats={subjectStats}
        isTruncated={isTruncated}
        edgeLimit={Number(props.meta.edge_limit ?? props.edges.length)}
      />
      <FlowSourceModal
        open={sourceModalOpen}
        loading={props.loading}
        uploadFiles={uploadFiles}
        onUploadFilesChange={setUploadFiles}
        onImportData={props.onImportData}
        onImportPaths={props.onImportPaths}
        historyItems={historyItems}
        selectedHistory={selectedHistory}
        onSelectedHistoryChange={setSelectedHistory}
        onRefreshHistory={refreshHistory}
        onLoadHistory={props.onLoadHistory}
        onClose={() => setSourceModalOpen(false)}
      />
      <SubjectDetailPanel
        node={props.selectedNode}
        stats={selectedSubjectStats}
        connectionOptions={subjectConnectionOptions}
        tagInput={props.tagInput}
        onTagInputChange={props.onTagInputChange}
        onSaveTag={props.onSaveTag}
        featureInput={props.featureInput}
        onFeatureInputChange={props.onFeatureInputChange}
        onSaveFeature={props.onSaveFeature}
        onDeleteFeature={props.onDeleteFeature}
        onDelete={props.onDeleteSelectedNode}
        onKindChange={props.onChangeSelectedNodeKind}
        connectionForm={props.nodeConnectionForm}
        outgoingEnabled={props.nodeOutgoingEnabled}
        incomingEnabled={props.nodeIncomingEnabled}
        onCreateConnections={props.onCreateSelectedNodeConnections}
        onClose={props.onCloseNodeDetail}
      />
      <FlowAddNodeModal
        open={props.addNodeOpen}
        onClose={props.onCloseAddNode}
        nodes={props.nodes}
        onFinish={() => {
          props.onAddNode();
          props.onCloseAddNode();
        }}
      />
      {props.directionRulePending && (
        <FlowDirectionRuleModal
          pending={props.directionRulePending}
          values={props.directionRuleValues}
          loading={false}
          onChange={() => {}}
          onConfirm={props.onConfirmDirectionRules}
          onCancel={props.onCloseDirectionRule}
        />
      )}
    </>
  );
}

function SubjectDetailPanel(props: {
  node: Node | null;
  stats: SubjectDetailStats | null;
  connectionOptions: Array<{ label: string; value: string }>;
  tagInput: string;
  onTagInputChange: (value: string) => void;
  onSaveTag: () => void;
  featureInput: string;
  onFeatureInputChange: (value: string) => void;
  onSaveFeature: () => void;
  onDeleteFeature: (feature: string) => void;
  onDelete: () => void;
  onKindChange: (kind: EntityKind) => void;
  connectionForm: FormInstance<NodeConnectionFormValues>;
  outgoingEnabled?: boolean;
  incomingEnabled?: boolean;
  onCreateConnections: (values: NodeConnectionFormValues) => void;
  onClose: () => void;
}) {
  const node = props.node;
  const stats = props.stats;
  const data = node?.data as Record<string, unknown> | undefined;
  const accountName = readNodeText(data?.accountName);
  const accountNo = readNodeText(data?.accountNo);
  const idNumber = readNodeText(data?.idNumber);
  const rawId = readNodeText(data?.rawEntityId) || node?.id || "";
  const label = accountName || readNodeText(data?.entityLabel) || accountNo || rawId;
  const layerLabel = readNodeText(data?.graphLayerLabel) || "当前画布";
  const tags = Array.isArray(data?.tags) ? (data.tags as unknown[]).map((item) => String(item)).filter(Boolean) : [];
  const features = stats?.features ?? [];
  const manualFeatures = stats?.manualFeatures ?? [];
  const title = maskSubject(label || accountNo || rawId);

  return (
    <Drawer
      title="主体详情"
      open={Boolean(node)}
      width={510}
      onClose={props.onClose}
      destroyOnHidden
      className="subject-detail-drawer"
    >
      {node && stats && (
        <div className="subject-detail-panel">
          <div className="subject-info-grid">
            <span>主体</span><strong>{title}</strong>
            <span>ID</span><code>{rawId}</code>
            <span>交易卡号</span><code>{accountNo || rawId}</code>
            {idNumber && <><span>证件号</span><code>{idNumber}</code></>}
            <span>画布</span><em>{layerLabel}</em>
            <span>类型</span>
            <Select<EntityKind>
              value={(data?.entityKind as EntityKind | undefined) ?? "unknown"}
              options={ENTITY_KIND_OPTIONS}
              onChange={props.onKindChange}
            />
            <span>标签</span>
            <div className="subject-tags">
              {tags.length ? tags.map((tag) => <Tag key={tag} color="green">{tag}</Tag>) : <small>--</small>}
            </div>
          </div>

          <Space.Compact className="full subject-add-input">
            <Input value={props.tagInput} onChange={(event) => props.onTagInputChange(event.target.value)} placeholder="标注，如：嫌疑账户、卡商、商户" />
            <Button icon={<TagsOutlined />} onClick={props.onSaveTag}>添加</Button>
          </Space.Compact>

          <Tabs
            className="subject-detail-tabs"
            items={[
              {
                key: "summary",
                label: "交易概要",
                children: (
                  <div className="subject-summary-pane">
                    <div className="subject-time-grid">
                      <span>首次交易时间</span><strong>{stats.firstTime || "--"}</strong>
                      <span>最近交易时间</span><strong>{stats.lastTime || "--"}</strong>
                      <span>最近流出时间</span><strong>{stats.lastOutTime || "--"}</strong>
                    </div>
                    <SubjectMetricPair leftLabel="流入金额" rightLabel="流出金额" left={stats.amountIn} right={stats.amountOut} money />
                    <SubjectMetricPair leftLabel="流入笔数" rightLabel="流出笔数" left={stats.inCount} right={stats.outCount} />
                    <SubjectMetricPair leftLabel="流入对象数" rightLabel="流出对象数" left={stats.inPeers} right={stats.outPeers} />
                    <div className="subject-feature-section">
                      <span>交易特征</span>
                      <div className="subject-feature-tags">
                        {features.length ? features.map((item) => (
                          <Tag key={item} color="purple" closable={manualFeatures.includes(item)} onClose={() => props.onDeleteFeature(item)}>
                            {item}
                          </Tag>
                        )) : <small>--</small>}
                      </div>
                      <Space.Compact className="full subject-add-input">
                        <Input value={props.featureInput} onChange={(event) => props.onFeatureInputChange(event.target.value)} placeholder="手动添加交易特征" />
                        <Button icon={<PlusOutlined />} onClick={props.onSaveFeature}>添加</Button>
                      </Space.Compact>
                    </div>
                  </div>
                ),
              },
              {
                key: "connect",
                label: "连接管理",
                children: (
                  <Form<NodeConnectionFormValues>
                    form={props.connectionForm}
                    layout="vertical"
                    initialValues={{ lineStyle: "solid", lineWidth: 1.2, outgoingEnabled: false, incomingEnabled: false, outgoingLinks: [{}], incomingLinks: [{}] }}
                    onFinish={props.onCreateConnections}
                  >
                    <div className="subject-connection-grid">
                      <Form.Item name="lineStyle" label="线条样式">
                        <Select options={[{ label: "实线", value: "solid" }, { label: "虚线", value: "dashed" }]} />
                      </Form.Item>
                      <Form.Item name="lineWidth" label="线条磅数">
                        <InputNumber className="full" min={0.5} max={8} step={0.1} precision={1} />
                      </Form.Item>
                    </div>
                    <Form.Item name="outgoingEnabled" valuePropName="checked">
                      <Checkbox>添加连接：{title} -&gt; 其他主体</Checkbox>
                    </Form.Item>
                    {props.outgoingEnabled && (
                      <SubjectConnectionList name="outgoingLinks" options={props.connectionOptions} placeholder={`${title} -> 选择主体`} buttonText="添加连接对象" />
                    )}
                    <Form.Item name="incomingEnabled" valuePropName="checked">
                      <Checkbox>添加被连接：其他主体 -&gt; {title}</Checkbox>
                    </Form.Item>
                    {props.incomingEnabled && (
                      <SubjectConnectionList name="incomingLinks" options={props.connectionOptions} placeholder={`选择主体 -> ${title}`} buttonText="添加被连接对象" />
                    )}
                    <Button block type="primary" icon={<LinkOutlined />} htmlType="submit" disabled={!props.connectionOptions.length}>
                      保存连接
                    </Button>
                  </Form>
                ),
              },
            ]}
          />

          <Button danger block icon={<DeleteOutlined />} onClick={props.onDelete}>
            删除该主体
          </Button>
        </div>
      )}
    </Drawer>
  );
}

function SubjectMetricPair(props: { leftLabel: string; rightLabel: string; left: number; right: number; money?: boolean }) {
  const total = Math.max(0, props.left) + Math.max(0, props.right);
  const leftPercent = total > 0 ? Math.max(6, Math.min(94, (props.left / total) * 100)) : 50;
  const format = props.money ? formatMoney : (value: number) => String(value || 0);
  return (
    <div className="subject-metric-pair">
      <div className="subject-ratio-bar">
        <span style={{ width: `${leftPercent}%` }} />
        <b />
      </div>
      <div className="subject-metric-values">
        <div><span>{props.leftLabel}</span><strong>{format(props.left)}</strong></div>
        <div><span>{props.rightLabel}</span><strong>{format(props.right)}</strong></div>
      </div>
    </div>
  );
}

function SubjectConnectionList(props: { name: "outgoingLinks" | "incomingLinks"; options: Array<{ label: string; value: string }>; placeholder: string; buttonText: string }) {
  return (
    <Form.List name={props.name}>
      {(fields, { add, remove }) => (
        <div className="subject-link-list">
          {fields.map((field) => (
            <Space key={field.key} align="start" className="subject-link-row">
              <Form.Item {...field} name={[field.name, "nodeId"]} rules={[{ required: true, message: "请选择主体" }]}>
                <Select showSearch optionFilterProp="label" placeholder={props.placeholder} options={props.options} />
              </Form.Item>
              <Form.Item {...field} name={[field.name, "amount"]}>
                <InputNumber min={0} precision={2} placeholder="金额" />
              </Form.Item>
              <Form.Item {...field} name={[field.name, "count"]}>
                <InputNumber min={0} precision={0} placeholder="笔数" />
              </Form.Item>
              <Button danger icon={<DeleteOutlined />} onClick={() => remove(field.name)} />
            </Space>
          ))}
          <Button block icon={<PlusOutlined />} onClick={() => add({})}>{props.buttonText}</Button>
        </div>
      )}
    </Form.List>
  );
}

function buildSubjectConnectionOptions(nodes: Node[], selectedNode: Node) {
  const layerId = selectedNode.data?.graphLayerId;
  const sameLayer = nodes.filter((node) => node.id !== selectedNode.id && String(node.data?.graphLayerId ?? "") === String(layerId ?? ""));
  const candidates = sameLayer.length ? sameLayer : nodes.filter((node) => node.id !== selectedNode.id);
  return candidates.map((node) => ({
    value: node.id,
    label: nodeDisplayText(node),
  }));
}

function nodeDisplayText(node: Node) {
  const data = node.data as Record<string, unknown>;
  const accountName = readNodeText(data.accountName);
  const accountNo = readNodeText(data.accountNo);
  if (accountName && accountNo) return `${accountName} ${accountNo}`;
  return accountName || accountNo || readNodeText(data.entityLabel) || node.id;
}

function maskSubject(value: string) {
  const text = value.trim();
  if (text.length <= 8) return text;
  return `${text.slice(0, 4)}...${text.slice(-4)}`;
}

function readNodeText(value: unknown) {
  return typeof value === "string" ? value.trim() : "";
}

function formatMoney(value: number) {
  return Number(value || 0).toLocaleString("zh-CN", { maximumFractionDigits: 0 });
}
