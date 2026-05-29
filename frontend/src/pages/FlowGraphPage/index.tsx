import { useEffect, useMemo, useState } from 'react';
import {
  Button,
  Collapse,
  Drawer,
  Input,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  message,
} from 'antd';
import {
  ApartmentOutlined,
} from '@ant-design/icons';
import {
  Background,
  Controls,
  MiniMap,
  ReactFlow,
  addEdge,
  useEdgesState,
  useNodesState,
  type Connection,
  type Edge,
  type Node,
  type OnConnect,
  type ReactFlowInstance,
} from '@xyflow/react';
import { toPng } from 'html-to-image';
import { getJson, postJson } from '../../api/client';
import type { FlowGraph } from '../../types';

function formatMoney(value: number) {
  return Number(value || 0).toLocaleString('zh-CN', { maximumFractionDigits: 0 });
}

function transformToReactFlow(
  graph: FlowGraph,
  setNodes: (nodes: Node[]) => void,
  setEdges: (edges: Edge[]) => void,
  reactFlowInstance: ReactFlowInstance | null,
) {
  const flowNodes: Node[] = graph.nodes.map((node, index) => {
    const total = node.amount_in + node.amount_out;
    const size = Math.max(40, Math.min(80, 40 + Math.log2(total + 1) * 8));
    return {
      id: node.id,
      type: 'default',
      position: {
        x: 100 + Math.cos((index / graph.nodes.length) * Math.PI * 2) * 300,
        y: 100 + Math.sin((index / graph.nodes.length) * Math.PI * 2) * 300,
      },
      data: {
        label: node.label,
        entityLabel: node.label,
        role: node.role,
        accountNo: node.account_no,
        accountName: node.account_name,
        idNumber: node.id_number,
        amount_in: node.amount_in,
        amount_out: node.amount_out,
        tx_count: node.tx_count,
        tags: node.tags,
        first_time: node.first_time,
        last_time: node.last_time,
        size,
      },
      style: {
        background: node.role === 'source' ? '#eef2ff' : node.role === 'target' ? '#fef3c7' : '#f5f5f5',
        border: `2px solid ${node.role === 'source' ? '#3b5bdb' : node.role === 'target' ? '#d97706' : '#d9d9d9'}`,
        borderRadius: 8,
        padding: '8px 12px',
        fontSize: 12,
        fontWeight: 500,
        color: '#172033',
        minWidth: size,
        minHeight: size,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
      } as Record<string, unknown>,
    };
  });

  const flowEdges: Edge[] = graph.edges.map((edge) => {
    const amount = edge.amount;
    const width = Math.max(0.5, Math.min(6, 0.5 + Math.log2(amount + 1) * 0.3));
    return {
      id: edge.id,
      source: edge.source,
      target: edge.target,
      label: formatMoney(amount) + (edge.tx_count > 1 ? ` (${edge.tx_count}笔)` : ''),
      data: {
        amount: edge.amount,
        tx_count: edge.tx_count,
        first_time: edge.first_time,
        last_time: edge.last_time,
        displayLabel: formatMoney(amount) + (edge.tx_count > 1 ? ` (${edge.tx_count}笔)` : ''),
      },
      style: {
        strokeWidth: width,
        stroke: amount > 1000000 ? '#dc2626' : amount > 100000 ? '#d97706' : '#6b7280',
      } as Record<string, unknown>,
      markerEnd: { type: 'arrowclosed' as const },
    };
  });

  setNodes(flowNodes);
  setEdges(flowEdges);

  setTimeout(() => {
    reactFlowInstance?.fitView({ duration: 300 });
  }, 100);
}

export function FlowGraphPage({
  sessionId,
  onSwitchToImport,
}: {
  sessionId: string | null;
  onSwitchToImport: () => void;
}) {
  const [graph, setGraph] = useState<FlowGraph | null>(null);
  const [nodes, setNodes, onNodesChange] = useNodesState<Node>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);
  const [reactFlowInstance, setReactFlowInstance] = useState<ReactFlowInstance | null>(null);
  const [loading, setLoading] = useState(false);
  const [searchText, setSearchText] = useState('');

  const [subjectIds, setSubjectIds] = useState<string[]>([]);
  const [minAmount, setMinAmount] = useState(0);
  const [pathSource, setPathSource] = useState<string | undefined>();
  const [pathTarget, setPathTarget] = useState<string | undefined>();
  const [pathResult, setPathResult] = useState<{ nodes: string[]; edges: string[] }>({ nodes: [], edges: [] });

  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerNode, setDrawerNode] = useState<Node | null>(null);

  const [selectedEdgeIds, setSelectedEdgeIds] = useState<string[]>([]);
  const [edgeDetailOpen, setEdgeDetailOpen] = useState(false);
  const [edgeDetailLoading, setEdgeDetailLoading] = useState(false);
  const [edgeDetail, setEdgeDetail] = useState<any>(null);

  const loadGraph = async () => {
    if (!sessionId) return;
    setLoading(true);
    try {
      const result = await getJson<FlowGraph>(`/api/flow/session/${sessionId}/graph`);
      if (result.nodes && result.edges) {
        setGraph(result);
        transformToReactFlow(result, setNodes, setEdges, reactFlowInstance);
      }
    } catch (e: any) {
      message.error(e.message || '加载流向图失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (sessionId) loadGraph();
  }, [sessionId]);

  const handleBuildGraph = async () => {
    if (!sessionId) {
      message.warning('请先导入数据');
      return;
    }
    setLoading(true);
    try {
      const result = await postJson<FlowGraph>('/api/flow/build', {
        session_id: sessionId,
      });
      setGraph(result);
      transformToReactFlow(result, setNodes, setEdges, reactFlowInstance);
      message.success(`流向图已生成: ${result.nodes.length} 节点, ${result.edges.length} 边`);
    } catch (e: any) {
      message.error(e.message || '生成流向图失败');
    } finally {
      setLoading(false);
    }
  };

  const onConnect: OnConnect = (connection: Connection) => {
    const newEdge: Edge = {
      id: `manual-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
      source: connection.source,
      target: connection.target,
      sourceHandle: connection.sourceHandle ?? undefined,
      targetHandle: connection.targetHandle ?? undefined,
      data: { amount: 0, tx_count: 0, displayLabel: '手动' },
      label: '手动',
    };
    setEdges((eds: Edge[]) => addEdge(newEdge, eds));
  };

  const handleNodeClick = (event: React.MouseEvent, node: Node) => {
    setDrawerNode(node);
    setDrawerOpen(true);
  };

  const handleEdgeClick = async (event: React.MouseEvent, edge: Edge) => {
    setSelectedEdgeIds([edge.id]);
    if (!sessionId) return;
    setEdgeDetailLoading(true);
    setEdgeDetailOpen(true);
    try {
      const result = await postJson<any>('/api/flow/edge-detail/imported', {
        session_id: sessionId,
        source: edge.source,
        target: edge.target,
        limit: 100,
      });
      setEdgeDetail(result);
    } catch (e: any) {
      message.error(e.message || '读取明细失败');
    } finally {
      setEdgeDetailLoading(false);
    }
  };

  const centerOnSubjects = (ids: string[]) => {
    setSubjectIds(ids);
    const targetNodes = nodes.filter((n) => ids.includes(n.id));
    if (targetNodes.length && reactFlowInstance) {
      const allX = targetNodes.map((n) => n.position.x);
      const allY = targetNodes.map((n) => n.position.y);
      const minX = Math.min(...allX);
      const maxX = Math.max(...allX);
      const minY = Math.min(...allY);
      const maxY = Math.max(...allY);
      reactFlowInstance.fitBounds(
        { x: minX - 100, y: minY - 100, width: maxX - minX + 200, height: maxY - minY + 200 },
        { duration: 300, padding: 0.2 },
      );
    }
  };

  const handleFindPath = () => {
    if (!pathSource || !pathTarget) {
      message.warning('请选择起点和终点主体');
      return;
    }
    const adjacency = new Map<string, string[]>();
    const edgeMap = new Map<string, string[]>();
    for (const e of edges) {
      if (!adjacency.has(e.source)) adjacency.set(e.source, []);
      adjacency.get(e.source)!.push(e.target);
      if (!edgeMap.has(e.source)) edgeMap.set(e.source, []);
      edgeMap.get(e.source)!.push(e.id);
    }
    const visited = new Set<string>();
    const queue: Array<{ node: string; path: string[]; edgePath: string[] }> = [
      { node: pathSource, path: [pathSource], edgePath: [] },
    ];
    visited.add(pathSource);
    while (queue.length) {
      const current = queue.shift()!;
      const neighbors = adjacency.get(current.node) || [];
      for (let i = 0; i < neighbors.length; i++) {
        const next = neighbors[i];
        if (visited.has(next)) continue;
        visited.add(next);
        const newPath = [...current.path, next];
        const newEdgePath = [...current.edgePath, edgeMap.get(current.node)?.[i] || ''].filter(Boolean);
        if (next === pathTarget) {
          setPathResult({ nodes: newPath, edges: newEdgePath });
          centerOnSubjects(newPath);
          message.success(`找到路径: ${newPath.length} 个节点`);
          return;
        }
        queue.push({ node: next, path: newPath, edgePath: newEdgePath });
      }
    }
    setPathResult({ nodes: [], edges: [] });
    message.info('未找到路径');
  };

  const handleExportCSV = () => {
    if (!graph) return;
    const csvRows = ['source,target,amount,tx_count,label,first_time,last_time'];
    for (const e of graph.edges) {
      const srcLabel = graph.nodes.find((n) => n.id === e.source)?.label || e.source;
      const tgtLabel = graph.nodes.find((n) => n.id === e.target)?.label || e.target;
      csvRows.push(
        `"${srcLabel}","${tgtLabel}",${e.amount},${e.tx_count},"${e.label}","${e.first_time || ''}","${e.last_time || ''}"`,
      );
    }
    const blob = new Blob([csvRows.join('\n')], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'funds_flow.csv';
    a.click();
    URL.revokeObjectURL(url);
    message.success('CSV 已导出');
  };

  const handleExportPNG = async () => {
    if (!reactFlowInstance) return;
    try {
      const container = document.querySelector('.react-flow__viewport') as HTMLElement;
      if (!container) return;
      const dataUrl = await toPng(container, {
        backgroundColor: '#ffffff',
        pixelRatio: 2,
      });
      const a = document.createElement('a');
      a.href = dataUrl;
      a.download = 'funds_flow.png';
      a.click();
      message.success('PNG 已导出');
    } catch (e) {
      message.error('导出失败');
    }
  };

  const visibleGraph = useMemo(() => {
    let filteredNodes = nodes;
    let filteredEdges = edges;

    if (searchText.trim()) {
      const keyword = searchText.trim().toLowerCase();
      filteredNodes = nodes.filter((n) => {
        const label = String(n.data?.entityLabel || n.data?.label || n.id).toLowerCase();
        return label.includes(keyword);
      });
      const nodeIdSet = new Set(filteredNodes.map((n) => n.id));
      filteredEdges = edges.filter((e) => nodeIdSet.has(e.source) || nodeIdSet.has(e.target));
    }

    if (subjectIds.length > 0) {
      const subjectSet = new Set(subjectIds);
      filteredEdges = filteredEdges.filter((e) => subjectSet.has(e.source) || subjectSet.has(e.target));
      const connectedIds = new Set<string>();
      for (const e of filteredEdges) {
        connectedIds.add(e.source);
        connectedIds.add(e.target);
      }
      filteredNodes = nodes.filter((n) => connectedIds.has(n.id));
    }

    if (pathResult.nodes.length) {
      const pathIdSet = new Set(pathResult.nodes);
      filteredNodes = nodes.filter((n) => pathIdSet.has(n.id));
      const pathEdgeIdSet = new Set(pathResult.edges);
      filteredEdges = edges.filter((e) => pathEdgeIdSet.has(e.id));
    }

    if (minAmount > 0) {
      filteredEdges = filteredEdges.filter((e) => Number(e.data?.amount || 0) >= minAmount);
    }

    return { nodes: filteredNodes, edges: filteredEdges };
  }, [nodes, edges, subjectIds, pathResult, minAmount, searchText]);

  const subjectOptions = useMemo(
    () => nodes.map((n) => ({ label: String(n.data?.entityLabel || n.data?.label || n.id), value: n.id })),
    [nodes],
  );

  const nodeLabels = useMemo(
    () => new Map(nodes.map((n) => [n.id, String(n.data?.entityLabel || n.data?.label || n.id)])),
    [nodes],
  );

  const insightItems = useMemo(() => {
    const items: Array<{ key: string; title: string; detail: string; subjects: string[] }> = [];
    const sorted = [...visibleGraph.edges].sort((a, b) => Number(b.data?.amount || 0) - Number(a.data?.amount || 0));
    if (sorted[0]) {
      const src = nodeLabels.get(sorted[0].source) || sorted[0].source;
      const tgt = nodeLabels.get(sorted[0].target) || sorted[0].target;
      items.push({
        key: 'largest',
        title: '最大金额交易',
        detail: `${src} → ${tgt}: ${formatMoney(Number(sorted[0].data?.amount))}`,
        subjects: [sorted[0].source, sorted[0].target],
      });
    }
    const degree = new Map<string, number>();
    for (const e of visibleGraph.edges) {
      degree.set(e.source, (degree.get(e.source) || 0) + 1);
      degree.set(e.target, (degree.get(e.target) || 0) + 1);
    }
    const sortedDegree = [...degree.entries()].sort((a, b) => b[1] - a[1]);
    if (sortedDegree[0] && sortedDegree[0][1] > 2) {
      items.push({
        key: 'dense',
        title: '高关联主体',
        detail: `${nodeLabels.get(sortedDegree[0][0]) || sortedDegree[0][0]} 关联 ${sortedDegree[0][1]} 条边`,
        subjects: [sortedDegree[0][0]],
      });
    }
    const adj = new Map<string, string[]>();
    for (const e of visibleGraph.edges) {
      if (!adj.has(e.source)) adj.set(e.source, []);
      adj.get(e.source)!.push(e.target);
    }
    for (const e of visibleGraph.edges) {
      if (adj.get(e.target)?.includes(e.source)) {
        items.push({
          key: `cycle-${e.id}`,
          title: '环形交易',
          detail: `${nodeLabels.get(e.source) || e.source} ↔ ${nodeLabels.get(e.target) || e.target}`,
          subjects: [e.source, e.target],
        });
        break;
      }
    }
    return items;
  }, [visibleGraph, nodeLabels]);

  const subjectStats = useMemo(() => {
    const stats = new Map<string, { amount: number; tx_count: number; degree: Set<string>; label: string }>();
    for (const e of visibleGraph.edges) {
      const srcLabel = nodeLabels.get(e.source) || e.source;
      const tgtLabel = nodeLabels.get(e.target) || e.target;
      if (!stats.has(e.source)) stats.set(e.source, { amount: 0, tx_count: 0, degree: new Set(), label: srcLabel });
      if (!stats.has(e.target)) stats.set(e.target, { amount: 0, tx_count: 0, degree: new Set(), label: tgtLabel });
      const s = stats.get(e.source)!;
      const t = stats.get(e.target)!;
      s.amount += Number(e.data?.amount || 0);
      s.tx_count += Number(e.data?.tx_count || 1);
      s.degree.add(e.target);
      t.amount += Number(e.data?.amount || 0);
      t.tx_count += Number(e.data?.tx_count || 1);
      t.degree.add(e.source);
    }
    return [...stats.entries()]
      .map(([id, stat]) => ({ id, label: stat.label, amount: stat.amount, tx_count: stat.tx_count, degree: stat.degree.size }))
      .sort((a, b) => b.amount - a.amount)
      .slice(0, 10);
  }, [visibleGraph, nodeLabels]);

  const visibleTotal = useMemo(() => visibleGraph.edges.reduce((sum, e) => sum + Number(e.data?.amount || 0), 0), [visibleGraph]);
  const strongest = useMemo(() => {
    const sorted = [...visibleGraph.edges].sort((a, b) => Number(b.data?.amount || 0) - Number(a.data?.amount || 0));
    return sorted[0] ? { amount: Number(sorted[0].data?.amount || 0) } : null;
  }, [visibleGraph]);

  return (
    <>
      <section className="flow-settings-bar">
        <Button onClick={handleBuildGraph} loading={loading}>
          {loading ? '生成中...' : '生成/刷新图'}
        </Button>
        <Input
          placeholder="搜索节点名称"
          value={searchText}
          onChange={(e) => setSearchText(e.target.value)}
          style={{ width: 180 }}
          allowClear
        />
        <Button onClick={handleExportCSV}>CSV</Button>
        <Button onClick={handleExportPNG}>PNG</Button>
        {!graph && (
          <Button type="link" onClick={onSwitchToImport}>去导入数据</Button>
        )}
      </section>

      <section className="panel graph-panel">
        <div className="graph-workspace">
          <div className="graph-main">
            <div className="flow-canvas-area">
              {graph ? (
                <ReactFlow
                  nodes={visibleGraph.nodes}
                  edges={visibleGraph.edges}
                  onNodesChange={onNodesChange}
                  onEdgesChange={onEdgesChange}
                  onConnect={onConnect}
                  onNodeClick={handleNodeClick}
                  onEdgeClick={handleEdgeClick}
                  onInit={setReactFlowInstance}
                  fitView
                  minZoom={0.02}
                  maxZoom={4}
                  selectionOnDrag
                  panOnDrag={[1, 2]}
                  selectNodesOnDrag={false}
                  elevateEdgesOnSelect
                >
                  <Controls showInteractive={false} />
                  <MiniMap
                    className="flow-minimap"
                    position="bottom-right"
                    pannable
                    zoomable
                    maskColor="transparent"
                    nodeBorderRadius={3}
                    nodeStrokeWidth={2}
                  />
                  <Background />
                </ReactFlow>
              ) : (
                <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100%', color: '#999', flexDirection: 'column', gap: 16 }}>
                  <ApartmentOutlined style={{ fontSize: 48, color: '#d9d9d9' }} />
                  <p>暂无数据，请先导入数据并生成流向图</p>
                  <Button type="primary" onClick={onSwitchToImport}>去导入数据</Button>
                </div>
              )}
            </div>
          </div>

          {graph && (
            <aside className="graph-inspector">
              <div className="inspector-header">
                <Space>
                  <ApartmentOutlined />
                  <strong>功能</strong>
                </Space>
              </div>

              {graph.meta?.truncated && (
                <div className="graph-alert" style={{ margin: 0, borderRadius: 0 }}>
                  后端已保留金额最高的 {String(graph.meta.edge_limit ?? 600)} 条聚合关系。
                </div>
              )}

              <Collapse
                className="inspector-collapse"
                defaultActiveKey={['filter', 'path', 'analysis']}
                items={[
                  {
                    key: 'data',
                    label: '数据摘要',
                    children: (
                      <div className="graph-mini-stat">
                        <span>{visibleGraph.nodes.length}/{nodes.length} 主体</span>
                        <span>{visibleGraph.edges.length}/{edges.length} 关系</span>
                      </div>
                    ),
                  },
                  {
                    key: 'filter',
                    label: '筛选分析',
                    children: (
                      <Space direction="vertical" size="middle" className="full">
                        <div className="inspector-title">
                          <strong>主体筛选</strong>
                        </div>
                        <Select
                          mode="multiple"
                          allowClear
                          showSearch
                          maxTagCount="responsive"
                          placeholder="选择主体查看连接"
                          optionFilterProp="label"
                          value={subjectIds}
                          options={subjectOptions}
                          onChange={(values) => {
                            setSubjectIds(values);
                            if (values.length) centerOnSubjects(values);
                          }}
                        />
                        {subjectIds.length > 0 && (
                          <Button size="small" onClick={() => setSubjectIds([])}>清除筛选</Button>
                        )}
                        <div className="inspector-title">
                          <strong>关系过滤</strong>
                          <Button size="small" type="link" onClick={() => setMinAmount(0)}>重置</Button>
                        </div>
                        <div className="filter-value">最小金额：{formatMoney(minAmount)}</div>

                        <div className="inspector-title">
                          <strong>路径追踪</strong>
                        </div>
                        <Select
                          allowClear
                          showSearch
                          placeholder="起点主体"
                          optionFilterProp="label"
                          value={pathSource}
                          options={subjectOptions}
                          onChange={(v) => { setPathSource(v); setPathResult({ nodes: [], edges: [] }); }}
                        />
                        <Select
                          allowClear
                          showSearch
                          placeholder="终点主体"
                          optionFilterProp="label"
                          value={pathTarget}
                          options={subjectOptions}
                          onChange={(v) => { setPathTarget(v); setPathResult({ nodes: [], edges: [] }); }}
                        />
                        <Button block type="primary" disabled={!pathSource || !pathTarget} onClick={handleFindPath}>
                          查找路径
                        </Button>
                        <div className="path-result">
                          {pathResult.nodes.length
                            ? pathResult.nodes.map((id) => nodeLabels.get(id) ?? id).join(' → ')
                            : pathSource && pathTarget ? '未找到路径' : '选择两端主体查找资金链路'}
                        </div>
                      </Space>
                    ),
                  },
                  {
                    key: 'analysis',
                    label: '数据分析',
                    children: (
                      <Space direction="vertical" size="middle" className="full">
                        <div className="insight-strip">
                          <div>
                            <span>过滤后金额</span>
                            <strong>{formatMoney(visibleTotal)}</strong>
                          </div>
                          <div>
                            <span>最大关系</span>
                            <strong>{strongest ? formatMoney(strongest.amount) : '-'}</strong>
                          </div>
                        </div>
                        <div className="inspector-section">
                          <div className="inspector-title">
                            <strong>关系清单</strong>
                            <span>点击聚焦</span>
                          </div>
                          <Table
                            size="small"
                            rowKey="id"
                            dataSource={visibleGraph.edges.slice(0, 12).map((e) => ({
                              id: e.id,
                              sourceId: e.source,
                              targetId: e.target,
                              sourceLabel: nodeLabels.get(e.source) || e.source,
                              targetLabel: nodeLabels.get(e.target) || e.target,
                              amount: Number(e.data?.amount || 0),
                              tx_count: Number(e.data?.tx_count || 1),
                            }))}
                            pagination={false}
                            onRow={(record) => ({
                              onClick: () => centerOnSubjects([record.sourceId, record.targetId]),
                            })}
                            columns={[
                              { title: '流向', dataIndex: 'sourceLabel', ellipsis: true, render: (_, r: any) => (
                                <span className="flow-route">{r.sourceLabel}<span>→</span>{r.targetLabel}</span>
                              )},
                              { title: '金额', dataIndex: 'amount', width: 92, align: 'right', render: (v: any) => formatMoney(Number(v)) },
                              { title: '笔', dataIndex: 'tx_count', width: 54, align: 'right' },
                            ]}
                          />
                        </div>
                        <div className="inspector-section">
                          <div className="inspector-title">
                            <strong>异常线索</strong>
                          </div>
                          <div className="insight-list">
                            {insightItems.map((item) => (
                              <button key={item.key} type="button" onClick={() => centerOnSubjects(item.subjects)}>
                                <strong>{item.title}</strong>
                                <span>{item.detail}</span>
                              </button>
                            ))}
                            {!insightItems.length && <div className="empty-mini">当前筛选下暂无明显线索</div>}
                          </div>
                        </div>
                        <div className="inspector-section">
                          <div className="inspector-title">
                            <strong>重点主体</strong>
                            <span>按关联金额</span>
                          </div>
                          <div className="subject-rank">
                            {subjectStats.map((item) => (
                              <button key={item.id} type="button" onClick={() => centerOnSubjects([item.id])}>
                                <span>{item.label}</span>
                                <strong>{formatMoney(item.amount)}</strong>
                                <em>{item.degree} 关系 · {item.tx_count} 笔</em>
                              </button>
                            ))}
                          </div>
                        </div>
                      </Space>
                    ),
                  },
                ]}
              />
            </aside>
          )}
        </div>
      </section>

      <Drawer
        title="主体详情"
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        width={420}
      >
        {drawerNode && (
          <Space direction="vertical" size="middle" className="full subject-detail">
            <div className="subject-identity">
              <div className="subject-row">
                <span>主体</span>
                <strong>{String(drawerNode.data?.entityLabel || drawerNode.data?.label || drawerNode.id)}</strong>
              </div>
              <div className="subject-row">
                <span>ID</span>
                <code>{drawerNode.id}</code>
              </div>
              {[
                { label: '交易卡号', value: String(drawerNode.data?.accountNo || ''), code: true },
                { label: '交易户名', value: String(drawerNode.data?.accountName || ''), code: false },
                { label: '身份证号', value: String(drawerNode.data?.idNumber || ''), code: true },
              ].filter((item) => item.value).map((item) => (
                <div className="subject-row" key={item.label}>
                  <span>{item.label}</span>
                  {item.code ? <code>{item.value}</code> : <strong>{item.value}</strong>}
                </div>
              ))}
              <div className="subject-row">
                <span>角色</span>
                <Tag color={String(drawerNode.data?.role || '') === 'source' ? 'blue' : String(drawerNode.data?.role || '') === 'target' ? 'orange' : 'default'}>
                  {String(drawerNode.data?.role || 'unknown') === 'source' ? '付款方' : String(drawerNode.data?.role || 'unknown') === 'target' ? '收款方' : '中间方'}
                </Tag>
              </div>
              <div className="subject-row">
                <span>标签</span>
                <div className="subject-tags">
                  {((drawerNode.data?.tags as string[]) || []).map((tag) => <Tag color="green" key={tag}>{tag}</Tag>)}
                  {!((drawerNode.data?.tags as string[]) || []).length && <em>--</em>}
                </div>
              </div>
            </div>
            <div className="subject-summary">
              <div className="subject-time-grid">
                <span>流入金额</span>
                <strong>{formatMoney(Number(drawerNode.data?.amount_in || 0))}</strong>
                <span>流出金额</span>
                <strong>{formatMoney(Number(drawerNode.data?.amount_out || 0))}</strong>
                <span>交易笔数</span>
                <strong>{Number(drawerNode.data?.tx_count || 0)}</strong>
                <span>首次交易</span>
                <strong>{String(drawerNode.data?.first_time || '--')}</strong>
                <span>最近交易</span>
                <strong>{String(drawerNode.data?.last_time || '--')}</strong>
              </div>
            </div>
          </Space>
        )}
      </Drawer>

      <EdgeDetailModal
        open={edgeDetailOpen}
        loading={edgeDetailLoading}
        detail={edgeDetail}
        onClose={() => { setEdgeDetailOpen(false); setEdgeDetail(null); }}
      />
    </>
  );
}

function EdgeDetailModal({
  open,
  loading,
  detail,
  onClose,
}: {
  open: boolean;
  loading: boolean;
  detail: any;
  onClose: () => void;
}) {
  const [search, setSearch] = useState('');
  const keyword = search.trim().toLowerCase();
  const rows = (detail?.rows ?? []).map((row: any, index: number) => ({ ...row, __row_id: index + 1 }))
    .filter((row: any) => {
      if (!keyword) return true;
      return Object.values(row).some((v: any) => String(v).toLowerCase().includes(keyword));
    });
  const columns = (detail?.columns ?? []).filter((col: string) => col !== 'ly_path').map((col: string) => ({
    title: col,
    dataIndex: col,
    key: col,
    width: 120,
    ellipsis: true,
    render: (value: unknown) => {
      if (value === null || value === undefined || value === '') return '-';
      if (typeof value === 'number') return value.toLocaleString('zh-CN');
      return String(value);
    },
  }));

  return (
    <Modal
      title="线条详细数据"
      open={open}
      onCancel={onClose}
      footer={null}
      width="90vw"
      centered
      destroyOnClose
    >
      <div className="edge-detail-modal">
        <div className="edge-detail-toolbar">
          <div>
            <strong>{detail ? `${detail.source} -> ${detail.target}` : '流水明细'}</strong>
            <span>
              {detail
                ? `${Number(detail.total_rows || 0).toLocaleString('zh-CN')} 笔`
                : '读取中...'}
            </span>
          </div>
          <Input.Search
            allowClear
            placeholder="搜索过滤全部字段"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            style={{ width: 240 }}
          />
        </div>
        <Table
          size="small"
          bordered
          loading={loading}
          rowKey="__row_id"
          dataSource={rows}
          columns={[{ title: '序号', dataIndex: '__row_id', key: '__row_id', width: 70, fixed: 'left' as const }, ...columns]}
          scroll={{ x: 'max-content', y: '50vh' }}
          pagination={{ pageSize: 50, showSizeChanger: true, pageSizeOptions: [20, 50, 100], showTotal: (total: number) => `共 ${total} 条` }}
        />
      </div>
    </Modal>
  );
}
