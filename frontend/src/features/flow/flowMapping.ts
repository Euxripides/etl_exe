import {
  FLOW_TEMPLATE_COLUMNS,
  FLOW_TEMPLATE_MAPPING,
  DETAIL_FILTER_FIELDS,
  SOURCE_FILTER_FIELDS,
  TARGET_FILTER_FIELDS,
  type FlowFieldMapping,
  type DetailFilterField,
  type SourceFilterField,
  type TargetFilterField,
} from './flowTypes';

export type ResolvedFlowMapping = Record<keyof typeof FLOW_TEMPLATE_MAPPING, string | undefined>;

export function flowTemplateMatches(columns: string[]) {
  const normalized = new Set(columns.map((column) => normalizeColumn(column)));
  return FLOW_TEMPLATE_COLUMNS.every((column) => normalized.has(column));
}

export function autoFlowMapping(columns: string[]): FlowFieldMapping {
  const mapping: FlowFieldMapping = {};
  for (const [key, templateColumn] of Object.entries(FLOW_TEMPLATE_MAPPING) as Array<[keyof typeof FLOW_TEMPLATE_MAPPING, string]>) {
    const exact = columns.find((column) => normalizeColumn(column) === templateColumn);
    if (exact) {
      mapping[key] = exact;
      continue;
    }
    const picked = pickColumn(columns, [templateColumn, templateColumn.replace(/^交易方/, '').replace(/^对手/, '').replace(/^交易对手/, '')]);
    if (picked) mapping[key] = picked;
  }
  for (const field of SOURCE_FILTER_FIELDS) {
    if (!mapping[field.value]) {
      const picked = pickColumn(columns, [...field.keywords]);
      if (picked) mapping[field.value] = picked;
    }
  }
  for (const field of TARGET_FILTER_FIELDS) {
    if (!mapping[field.value]) {
      const picked = pickColumn(columns, [...field.keywords]);
      if (picked) mapping[field.value] = picked;
    }
  }
  for (const field of DETAIL_FILTER_FIELDS) {
    if (!mapping[field.value]) {
      const picked = pickColumn(columns, [...field.keywords]);
      if (picked) mapping[field.value] = picked;
    }
  }
  return mapping;
}

export function sanitizeFlowMapping(mapping: FlowFieldMapping, columns: string[]): FlowFieldMapping {
  const available = new Set(columns);
  const normalizedColumns = new Map(columns.map((column) => [normalizeColumn(column), column]));
  const normalizedMapping = normalizeSavedFlowMapping(mapping);
  const clean: FlowFieldMapping = {};
  for (const [key, value] of Object.entries(normalizedMapping) as Array<[keyof typeof FLOW_TEMPLATE_MAPPING, string | undefined]>) {
    if (!value) continue;
    if (available.has(value)) {
      clean[key] = value;
      continue;
    }
    const normalized = normalizedColumns.get(normalizeColumn(value));
    if (normalized) clean[key] = normalized;
  }
  return clean;
}

export function resolveEffectiveFlowMapping(mapping: FlowFieldMapping, columns: string[]): ResolvedFlowMapping {
  const auto = autoFlowMapping(columns);
  const merged = { ...auto, ...mapping } as FlowFieldMapping;
  const sourceColumn = merged.source_column || merged.source_name_column || merged.source_account_column || merged.source_id_column;
  const targetColumn = merged.target_column || merged.target_name_column || merged.target_card_column || merged.target_id_column;
  return {
    ...merged,
    source_column: sourceColumn,
    target_column: targetColumn,
  } as ResolvedFlowMapping;
}

export function resolveSourceFilterRawColumn(field: SourceFilterField, mapping: ResolvedFlowMapping, columns: string[]) {
  const mapped = mapping[field];
  if (mapped && columns.includes(mapped)) return mapped;
  const config = SOURCE_FILTER_FIELDS.find((item) => item.value === field);
  return config ? pickColumn(columns, [...config.keywords]) : undefined;
}

export function resolveTargetFilterRawColumn(field: TargetFilterField, mapping: ResolvedFlowMapping, columns: string[]) {
  const mapped = mapping[field];
  if (mapped && columns.includes(mapped)) return mapped;
  const config = TARGET_FILTER_FIELDS.find((item) => item.value === field);
  return config ? pickColumn(columns, [...config.keywords]) : undefined;
}

export function resolveDetailFilterRawColumn(field: DetailFilterField, mapping: ResolvedFlowMapping, columns: string[]) {
  const mapped = mapping[field];
  if (mapped && columns.includes(mapped)) return mapped;
  const config = DETAIL_FILTER_FIELDS.find((item) => item.value === field);
  return config ? pickColumn(columns, [...config.keywords]) : undefined;
}

export function requiredFlowMappingMissing(mapping: FlowFieldMapping) {
  return [
    !mapping.source_column ? '交易方字段' : '',
    !mapping.target_column ? '交易对手字段' : '',
    !mapping.amount_column ? '交易金额字段' : '',
  ].filter(Boolean);
}

export function pickColumn(columns: string[], keywords: string[]) {
  const normalizedKeywords = keywords.map((keyword) => normalizeColumn(keyword).toLowerCase()).filter(Boolean);
  const exact = columns.find((column) => normalizedKeywords.includes(normalizeColumn(column).toLowerCase()));
  if (exact) return exact;
  return columns.find((column) => normalizedKeywords.some((keyword) => normalizeColumn(column).toLowerCase().includes(keyword)));
}

type BackendSavedFieldMapping = {
  source_column?: unknown;
  target_field?: unknown;
};

const BACKEND_TARGET_TO_FRONTEND_KEY: Record<string, keyof typeof FLOW_TEMPLATE_MAPPING> = {
  付款方户名: 'source_name_column',
  付款方账号: 'source_account_column',
  付款方证件号: 'source_id_column',
  收款方户名: 'target_name_column',
  收款方账号: 'target_card_column',
  收款方证件号: 'target_id_column',
  交易金额: 'amount_column',
  交易时间: 'time_column',
  收支方向: 'direction_column',
  交易流水号: 'serial_column',
  交易摘要: 'summary_column',
  交易备注: 'remark_column',
};

function normalizeSavedFlowMapping(mapping: FlowFieldMapping | unknown): FlowFieldMapping {
  if (Array.isArray(mapping)) {
    const converted: FlowFieldMapping = {};
    for (const item of mapping as BackendSavedFieldMapping[]) {
      const targetField = typeof item?.target_field === 'string' ? item.target_field : '';
      const sourceColumn = typeof item?.source_column === 'string' ? item.source_column : '';
      const key = BACKEND_TARGET_TO_FRONTEND_KEY[targetField];
      if (key && sourceColumn) converted[key] = sourceColumn;
    }
    if (converted.source_name_column && !converted.source_column) converted.source_column = converted.source_name_column;
    if (converted.target_name_column && !converted.target_column) converted.target_column = converted.target_name_column;
    return converted;
  }
  if (!mapping || typeof mapping !== 'object') return {};
  return mapping as FlowFieldMapping;
}

function normalizeColumn(column: unknown) {
  return typeof column === 'string' ? column.trim().replace(/^\uFEFF/, '') : '';
}
