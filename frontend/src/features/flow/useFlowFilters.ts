import { useEffect, useMemo, useRef, useState } from 'react';



import message from 'antd/es/message';



import {



  pickColumn,



  resolveDetailFilterRawColumn,



  resolveEffectiveFlowMapping,



  resolveSourceFilterRawColumn,



  resolveTargetFilterRawColumn,



} from './flowMapping';



import { loadFlowValues } from './flowApi';



import type {



  FlowFieldMapping,



  DetailFilterField,



  DetailFilterMatchMode,



  DetailFilterPayload,



  DetailFilterState,



  ImportedDataset,



  SourceFilterField,



  SourceFilterPayload,



  SourceFilterState,



  TargetFilterField,



  TargetFilterPayload,



  TargetFilterState,



} from './flowTypes';



import {



  DETAIL_FILTER_FIELDS,



  SOURCE_FILTER_FIELDS,



  TARGET_FILTER_FIELDS,



} from './flowTypes';



import { normalizeDirectionFilterValues } from './flowAnalysis';

const LARGE_IMPORT_VALUE_PRELOAD_LIMIT = 100000;







export function useFlowFilters(importedDataset: ImportedDataset | null, fieldMapping: FlowFieldMapping) {



  const [sourceFilters, setSourceFilters] = useState<SourceFilterState[]>([]);



  const [targetFilters, setTargetFilters] = useState<TargetFilterState[]>([]);



  const [detailFilters, setDetailFilters] = useState<DetailFilterState[]>([]);



  const [amountColumn, setAmountColumn] = useState<string>();



  const [timeColumn, setTimeColumn] = useState<string>();



  const [directionColumn, setDirectionColumn] = useState<string>();



  const [directionValues, setDirectionValues] = useState<string[]>(['进', '出']);



  const [sourceValueOptionsByField, setSourceValueOptionsByField] = useState<Record<string, Array<{ label: string; value: string }>>>({});



  const [targetValueOptionsByField, setTargetValueOptionsByField] = useState<Record<string, Array<{ label: string; value: string }>>>({});



  const [detailValueOptionsByField, setDetailValueOptionsByField] = useState<Record<string, Array<{ label: string; value: string }>>>({});



  const [sourceLabelValues, setSourceLabelValues] = useState<string[]>([]);



  const [targetLabelValues, setTargetLabelValues] = useState<string[]>([]);



  const [sourceLabelOptions, setSourceLabelOptions] = useState<Array<{ label: string; value: string }>>([]);



  const [targetLabelOptions, setTargetLabelOptions] = useState<Array<{ label: string; value: string }>>([]);



  const [dateRange, setDateRange] = useState<any>(null);



  const [appendGraph, setAppendGraph] = useState(false);



  const [smartPrompt, setSmartPrompt] = useState('');







  const datasetSessionId = importedDataset?.session_id ?? '';



  const datasetSessionRef = useRef<string>('');
  const valuePreloadKeyRef = useRef<string>('');







  useEffect(() => {



    datasetSessionRef.current = datasetSessionId;



  }, [datasetSessionId]);







  async function loadFieldValues(column: string | undefined, setter: (items: Array<{ label: string; value: string }>) => void, search = '', silent = false) {



    if (!importedDataset || !column) return;



    const sessionId = importedDataset.session_id;



    const { response, payload } = await loadFlowValues(sessionId, column, search);



    if (datasetSessionRef.current !== sessionId) return;



    if (!response.ok) {



      if (!silent) message.error(payload.detail || '读取筛选值失败');



      return;



    }



    const options = Array.isArray(payload.options) && payload.options.length
      ? payload.options
      : (payload.values ?? []).map((value: string) => ({ label: value, value }));
    setter(options);



  }

  useEffect(() => {



    setSourceValueOptionsByField({});



    setTargetValueOptionsByField({});



    setDetailValueOptionsByField({});



    setSourceLabelOptions([]);



    setTargetLabelOptions([]);



    setSourceFilters([]);



    setTargetFilters([]);



    setDetailFilters([]);



    setDirectionValues(['进', '出']);



    setSourceLabelValues([]);



    setTargetLabelValues([]);



    setDateRange(null);



    if (!importedDataset) {



      setAmountColumn(undefined);



      setTimeColumn(undefined);



      setDirectionColumn(undefined);



      return;



    }



    const columns = importedDataset.columns;



    setAmountColumn(pickColumn(columns, ['交易金额', '金额', 'amount', 'money', '交易额']));



    setTimeColumn(pickColumn(columns, ['交易时间', '时间', '日期', 'time', 'date']));



    setDirectionColumn(pickColumn(columns, ['收付标志', '进出标志', '借贷标志', '借贷方向', '方向', '收支类型', 'direction']));



  }, [datasetSessionId, importedDataset]);







  const effectiveMapping = useMemo(



    () => resolveEffectiveFlowMapping(fieldMapping, importedDataset?.columns ?? []),



    [fieldMapping, importedDataset],



  );

  const mappedDetailFields = useMemo(
    () => DETAIL_FILTER_FIELDS
      .filter((field) => resolveDetailFilterRawColumn(field.value, effectiveMapping, importedDataset?.columns ?? []))
      .map((field) => field.value),
    [effectiveMapping, importedDataset],
  );

  const mappedDetailFieldKey = mappedDetailFields.join('|');

  useEffect(() => {
    if (!datasetSessionId || !mappedDetailFields.length) return;
    setDetailFilters((current) => {
      const active = new Set(current.map((filter) => filter.field));
      const next = [...current];
      for (const field of mappedDetailFields) {
        if (!active.has(field)) next.push({ field, values: [] });
      }
      return next.length === current.length ? current : next;
    });
  }, [datasetSessionId, mappedDetailFieldKey]);



  const sourceLabelColumn = effectiveMapping.source_label_column;



  const targetLabelColumn = effectiveMapping.target_label_column;

  useEffect(() => {
    if (!importedDataset || !datasetSessionId) return;
    const preloadKey = datasetSessionId + '|' + JSON.stringify(effectiveMapping);
    if (valuePreloadKeyRef.current === preloadKey) return;
    valuePreloadKeyRef.current = preloadKey;

    const timer = window.setTimeout(() => {
      const canUsePreloadedValues = (importedDataset.rows ?? 0) <= LARGE_IMPORT_VALUE_PRELOAD_LIMIT;
      const colVals = canUsePreloadedValues ? importedDataset.column_values : undefined;
      if (colVals) {
        for (const field of SOURCE_FILTER_FIELDS) {
          const rawColumn = resolveSourceFilterRawColumn(field.value, effectiveMapping, importedDataset.columns ?? []);
          if (!rawColumn || !colVals[rawColumn]) continue;
          setSourceValueOptionsByField((current) => ({ ...current, [field.value]: colVals[rawColumn].map((v) => ({ label: v, value: v })) }));
        }
        for (const field of TARGET_FILTER_FIELDS) {
          const rawColumn = resolveTargetFilterRawColumn(field.value, effectiveMapping, importedDataset.columns ?? []);
          if (!rawColumn || !colVals[rawColumn]) continue;
          setTargetValueOptionsByField((current) => ({ ...current, [field.value]: colVals[rawColumn].map((v) => ({ label: v, value: v })) }));
        }
        for (const field of DETAIL_FILTER_FIELDS) {
          const rawColumn = resolveDetailFilterRawColumn(field.value, effectiveMapping, importedDataset.columns ?? []);
          if (!rawColumn || !colVals[rawColumn]) continue;
          setDetailValueOptionsByField((current) => ({ ...current, [field.value]: colVals[rawColumn].map((v) => ({ label: v, value: v })) }));
        }
        if (sourceLabelColumn && colVals[sourceLabelColumn]) {
          setSourceLabelOptions(colVals[sourceLabelColumn].map((v) => ({ label: v, value: v })));
        }
        if (targetLabelColumn && colVals[targetLabelColumn]) {
          setTargetLabelOptions(colVals[targetLabelColumn].map((v) => ({ label: v, value: v })));
        }
        return;
      }
      if (!canUsePreloadedValues) return;
      for (const field of SOURCE_FILTER_FIELDS) {
        const rawColumn = resolveSourceFilterRawColumn(field.value, effectiveMapping, importedDataset.columns ?? []);
        if (!rawColumn) continue;
        loadFieldValues(rawColumn, (items) => setSourceValueOptionsByField((current) => ({ ...current, [field.value]: items })), '', true);
      }
      for (const field of TARGET_FILTER_FIELDS) {
        const rawColumn = resolveTargetFilterRawColumn(field.value, effectiveMapping, importedDataset.columns ?? []);
        if (!rawColumn) continue;
        loadFieldValues(rawColumn, (items) => setTargetValueOptionsByField((current) => ({ ...current, [field.value]: items })), '', true);
      }
      for (const field of DETAIL_FILTER_FIELDS) {
        const rawColumn = resolveDetailFilterRawColumn(field.value, effectiveMapping, importedDataset.columns ?? []);
        if (!rawColumn) continue;
        loadFieldValues(rawColumn, (items) => setDetailValueOptionsByField((current) => ({ ...current, [field.value]: items })), '', true);
      }
      if (sourceLabelColumn) {
        loadFieldValues(sourceLabelColumn, setSourceLabelOptions, '', true);
      }
      if (targetLabelColumn) {
        loadFieldValues(targetLabelColumn, setTargetLabelOptions, '', true);
      }
    }, 0);

    return () => window.clearTimeout(timer);
  }, [datasetSessionId, effectiveMapping, importedDataset, sourceLabelColumn, targetLabelColumn]);







  const importedColumnOptions = (importedDataset?.columns ?? []).map((column) => ({ label: column, value: column }));







  const effectiveSourceFilters = sourceFilters.some((filter) => filter.field === 'source_account_column' && filter.values.length)
    ? sourceFilters.filter((filter) => filter.field === 'source_account_column')
    : sourceFilters;

  const sourceFilterPayload: SourceFilterPayload[] = effectiveSourceFilters



    .reduce<SourceFilterPayload[]>((items, filter) => {



      const config = SOURCE_FILTER_FIELDS.find((field) => field.value === filter.field);
      const rawColumn = resolveSourceFilterRawColumn(filter.field, effectiveMapping, importedDataset?.columns ?? []);



      if (config && rawColumn && filter.values.length) items.push({ column: config.normalizedColumn, raw_column: rawColumn, values: filter.values });



      return items;



    }, []);



  const effectiveTargetFilters = targetFilters.some((filter) => filter.field === 'target_card_column' && filter.values.length)
    ? targetFilters.filter((filter) => filter.field === 'target_card_column')
    : targetFilters;

  const targetFilterPayload: TargetFilterPayload[] = effectiveTargetFilters



    .reduce<TargetFilterPayload[]>((items, filter) => {



      const config = TARGET_FILTER_FIELDS.find((field) => field.value === filter.field);
      const rawColumn = resolveTargetFilterRawColumn(filter.field, effectiveMapping, importedDataset?.columns ?? []);



      if (config && rawColumn && filter.values.length) items.push({ column: config.normalizedColumn, raw_column: rawColumn, values: filter.values });



      return items;



    }, []);



  const detailFilterPayload: DetailFilterPayload[] = detailFilters



    .reduce<DetailFilterPayload[]>((items, filter) => {



      const config = DETAIL_FILTER_FIELDS.find((field) => field.value === filter.field);
      const rawColumn = resolveDetailFilterRawColumn(filter.field, effectiveMapping, importedDataset?.columns ?? []);



      if (config && rawColumn && filter.values.length) {
        items.push({
          column: config.normalizedColumn,
          raw_column: rawColumn,
          values: filter.values,
          match_mode: detailFilterSupportsMatchMode(filter.field) ? (filter.matchMode ?? 'exact') : 'exact',
        });
      }



      return items;



    }, []);







  const directionFilterPayload = normalizeDirectionFilterValues(directionValues);



  const startDatePayload = dateRange?.[0]?.format?.('YYYY-MM-DD HH:mm:ss');



  const endDatePayload = dateRange?.[1]?.format?.('YYYY-MM-DD HH:mm:ss');



  const hasAuditFilter =



    sourceFilterPayload.length > 0 ||



    targetFilterPayload.length > 0 ||



    detailFilterPayload.length > 0 ||



    Boolean(sourceLabelColumn && sourceLabelValues.length) ||



    Boolean(targetLabelColumn && targetLabelValues.length) ||



    directionFilterPayload.length > 0 ||



    Boolean(startDatePayload || endDatePayload);





  const filterPayload = {



    source_column: effectiveMapping.source_column,



    source_account_column: effectiveMapping.source_account_column,



    source_name_column: effectiveMapping.source_name_column,



    source_id_column: effectiveMapping.source_id_column,



    source_label_column: sourceLabelColumn,



    target_column: effectiveMapping.target_column,



    target_card_column: effectiveMapping.target_card_column,



    target_name_column: effectiveMapping.target_name_column,



    target_id_column: effectiveMapping.target_id_column,



    target_label_column: targetLabelColumn,



    serial_column: effectiveMapping.serial_column,



    summary_column: effectiveMapping.summary_column,



    remark_column: effectiveMapping.remark_column,



    amount_column: effectiveMapping.amount_column ?? amountColumn,



    time_column: effectiveMapping.time_column ?? timeColumn,



    direction_column: effectiveMapping.direction_column ?? directionColumn,



    source_filters: sourceFilterPayload,



    target_filters: targetFilterPayload,



    detail_filters: detailFilterPayload,



    source_values: sourceFilterPayload.flatMap((filter) => filter.values),



    target_values: targetFilterPayload.flatMap((filter) => filter.values),



    source_label_values: sourceLabelColumn ? sourceLabelValues : [],



    target_label_values: targetLabelColumn ? targetLabelValues : [],



    directions: directionFilterPayload,



    start_date: startDatePayload,



    end_date: endDatePayload,

    max_edges: hasAuditFilter ? 1200 : 600,



    append: appendGraph,



  };







  function addSourceFilter(field?: SourceFilterField) {



    if (!field) return;



    setSourceFilters((current) => current.some((item) => item.field === field) ? current : [...current, { field, values: [] }]);



  }







  function removeSourceFilter(field: SourceFilterField) {



    setSourceFilters((current) => current.filter((item) => item.field !== field));



    setSourceValueOptionsByField((current) => {



      const next = { ...current };



      delete next[field];



      return next;



    });



  }







  function updateSourceFilterValues(field: SourceFilterField, values: string[]) {



    setSourceFilters((current) => current.map((item) => item.field === field ? { ...item, values } : item));



  }







  function loadSourceFilterValues(field: SourceFilterField, search = '') {
    const existing = sourceValueOptionsByField[field];
    if (!search && existing && existing.length) return;



    const rawColumn = resolveSourceFilterRawColumn(field, effectiveMapping, importedDataset?.columns ?? []);



    if (!rawColumn) {



      message.warning('请先在?字段映射 / 模板说明"里选择对应的交易方字段。');



      return;



    }



    loadFieldValues(rawColumn, (items) => setSourceValueOptionsByField((current) => ({ ...current, [field]: items })), search);



  }







  function addTargetFilter(field?: TargetFilterField) {



    if (!field) return;



    setTargetFilters((current) => current.some((item) => item.field === field) ? current : [...current, { field, values: [] }]);



  }







  function removeTargetFilter(field: TargetFilterField) {



    setTargetFilters((current) => current.filter((item) => item.field !== field));



    setTargetValueOptionsByField((current) => {



      const next = { ...current };



      delete next[field];



      return next;



    });



  }







  function updateTargetFilterValues(field: TargetFilterField, values: string[]) {



    setTargetFilters((current) => current.map((item) => item.field === field ? { ...item, values } : item));



  }







  function loadTargetFilterValues(field: TargetFilterField, search = '') {
    const existing = targetValueOptionsByField[field];
    if (!search && existing && existing.length) return;



    const rawColumn = resolveTargetFilterRawColumn(field, effectiveMapping, importedDataset?.columns ?? []);



    if (!rawColumn) {



      message.warning('请先在?字段映射 / 模板说明"里选择对应的交易对手字段。');



      return;



    }



    loadFieldValues(rawColumn, (items) => setTargetValueOptionsByField((current) => ({ ...current, [field]: items })), search);



  }



  function addDetailFilter(field?: DetailFilterField) {



    if (!field) return;



    setDetailFilters((current) => current.some((item) => item.field === field) ? current : [...current, { field, values: [], matchMode: detailFilterSupportsMatchMode(field) ? 'exact' : undefined }]);



  }



  function removeDetailFilter(field: DetailFilterField) {



    setDetailFilters((current) => current.filter((item) => item.field !== field));



    setDetailValueOptionsByField((current) => {



      const next = { ...current };



      delete next[field];



      return next;



    });



  }



  function updateDetailFilterValues(field: DetailFilterField, values: string[]) {



    setDetailFilters((current) => current.map((item) => item.field === field ? { ...item, values } : item));



  }

  function updateDetailFilterMatchMode(field: DetailFilterField, matchMode: DetailFilterMatchMode) {
    if (!detailFilterSupportsMatchMode(field)) return;
    setDetailFilters((current) => current.map((item) => item.field === field ? { ...item, matchMode } : item));
  }



  function loadDetailFilterValues(field: DetailFilterField, search = '') {
    const existing = detailValueOptionsByField[field];
    if (!search && existing && existing.length) return;



    const rawColumn = resolveDetailFilterRawColumn(field, effectiveMapping, importedDataset?.columns ?? []);



    if (!rawColumn) return;



    loadFieldValues(rawColumn, (items) => setDetailValueOptionsByField((current) => ({ ...current, [field]: items })), search);



  }







  return {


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
    setSourceLabelOptions,



    targetLabelOptions,
    setTargetLabelOptions,



    dateRange,



    setDateRange,



    appendGraph,



    setAppendGraph,



    smartPrompt,



    setSmartPrompt,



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



  };;



}

function detailFilterSupportsMatchMode(field: DetailFilterField) {
  return field === 'summary_column' || field === 'remark_column';
}



