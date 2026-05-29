export type FlowNode = {
  id: string;
  label: string;
  role: string;
  account_no?: string;
  account_name?: string;
  id_number?: string;
  amount_in: number;
  amount_out: number;
  tx_count: number;
  first_time?: string;
  last_time?: string;
  tags: string[];
};

export type FlowEdge = {
  id: string;
  source: string;
  target: string;
  amount: number;
  tx_count: number;
  label: string;
  first_time?: string;
  last_time?: string;
};

export type FlowGraph = {
  nodes: FlowNode[];
  edges: FlowEdge[];
  meta?: {
    total_edges: number;
    total_nodes: number;
    truncated: boolean;
    edge_limit?: number;
  };
};

export type FieldMapping = {
  source_column: string;
  target_field: string;
};

export type ImportResult = {
  session_id: string;
  total_rows: number;
  success_rows: number;
  failed_rows: number;
  columns: string[];
  preview?: Record<string, unknown>[];
  flow_graph?: FlowGraph;
  errors?: string[];
};

export type LicenseStatus = {
  ok: boolean;
  licensed: boolean;
  customer?: string;
  machineMatched?: boolean;
  features?: string[];
  licenseExpiresAt?: string;
  machineCode?: string;
  reason?: string;
};

export type FlowFilter = {
  source_ids?: string[];
  target_ids?: string[];
  min_amount?: number;
  max_amount?: number;
  direction?: string;
  start_time?: string;
  end_time?: string;
  search_text?: string;
};
