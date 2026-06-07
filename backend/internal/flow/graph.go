package flow

import (
	"fmt"
	"sort"
)

func BuildFlowGraph(rows []StandardRow, maxEdges int) *FlowGraph {
	nodesMap := make(map[string]*FlowNode)
	edgeKeyMap := make(map[string]*FlowEdge)

	for _, row := range rows {
		if row.Direction != "进" && row.Direction != "出" {
			continue
		}

		var sourceID, targetID string

		if row.Direction == "出" {
			sourceID = resolveNodeID(row.PayerAccount, row.PayerIDNumber, row.PayerName)
			targetID = resolveNodeID(row.PayeeAccount, row.PayeeIDNumber, row.PayeeName)
		} else {
			sourceID = resolveNodeID(row.PayeeAccount, row.PayeeIDNumber, row.PayeeName)
			targetID = resolveNodeID(row.PayerAccount, row.PayerIDNumber, row.PayerName)
		}

		if sourceID == "" || targetID == "" || sourceID == targetID {
			continue
		}

		sourceNode, ok := nodesMap[sourceID]
		if !ok {
			label := getLabel(row, sourceID)
			sourceNode = &FlowNode{
				ID:    sourceID,
				Label: label,
				Role:  "entity",
				Tags:  []string{},
			}
			nodesMap[sourceID] = sourceNode
		}

		targetNode, ok := nodesMap[targetID]
		if !ok {
			label := getLabel(row, targetID)
			targetNode = &FlowNode{
				ID:    targetID,
				Label: label,
				Role:  "entity",
				Tags:  []string{},
			}
			nodesMap[targetID] = targetNode
		}

		if row.Direction == "出" {
			sourceNode.AmountOut += FormatAmount(row.Amount)
			sourceNode.TxCount++
			sourceNode.OutCount++
		} else {
			sourceNode.AmountIn += FormatAmount(row.Amount)
			sourceNode.TxCount++
			sourceNode.InCount++
		}

		updateNodeIdentity(sourceNode, row, sourceID)
		updateNodeIdentity(targetNode, row, targetID)

		if row.TransactionTime != "" {
			if sourceNode.FirstTime == "" || row.TransactionTime < sourceNode.FirstTime {
				sourceNode.FirstTime = row.TransactionTime
			}
			if sourceNode.LastTime == "" || row.TransactionTime > sourceNode.LastTime {
				sourceNode.LastTime = row.TransactionTime
			}
		}

		edgeKey := fmt.Sprintf("%s|%s", sourceID, targetID)
		edge, ok := edgeKeyMap[edgeKey]
		if !ok {
			edge = &FlowEdge{
				ID:     fmt.Sprintf("edge-%s-%s", sourceID, targetID),
				Source: sourceID,
				Target: targetID,
			}
			edgeKeyMap[edgeKey] = edge
		}

		amt := FormatAmount(row.Amount)
		edge.Amount += amt
		edge.TxCount++
		if amt > edge.MaxAmount {
			edge.MaxAmount = amt
		}

		if row.TransactionTime != "" {
			if edge.FirstTime == "" || row.TransactionTime < edge.FirstTime {
				edge.FirstTime = row.TransactionTime
			}
			if edge.LastTime == "" || row.TransactionTime > edge.LastTime {
				edge.LastTime = row.TransactionTime
			}
		}
	}

	for _, edge := range edgeKeyMap {
		edge.AvgAmount = edge.Amount / float64(edge.TxCount)
		edge.Label = fmt.Sprintf("%.2f (%d笔)", edge.Amount, edge.TxCount)
	}

	for _, node := range nodesMap {
		node.Degree = node.InCount + node.OutCount
	}

	var nodeList []FlowNode
	for _, node := range nodesMap {
		nodeList = append(nodeList, *node)
	}

	for i := range nodeList {
		if nodeList[i].AccountName != "" && nodeList[i].Label == nodeList[i].ID {
			nodeList[i].Label = nodeList[i].AccountName
		}
	}

	sort.Slice(nodeList, func(i, j int) bool {
		return nodeList[i].ID < nodeList[j].ID
	})

	var edgeList []FlowEdge
	for _, edge := range edgeKeyMap {
		edgeList = append(edgeList, *edge)
	}

	sort.Slice(edgeList, func(i, j int) bool {
		return edgeList[i].Amount > edgeList[j].Amount
	})

	truncated := false
	if maxEdges > 0 && len(edgeList) > maxEdges {
		edgeList = edgeList[:maxEdges]
		truncated = true
	}

	connectedNodes := make(map[string]bool, len(edgeList)*2)
	for _, edge := range edgeList {
		connectedNodes[edge.Source] = true
		connectedNodes[edge.Target] = true
	}
	filteredNodes := make([]FlowNode, 0, len(connectedNodes))
	for _, node := range nodeList {
		if connectedNodes[node.ID] {
			filteredNodes = append(filteredNodes, node)
		}
	}

	meta := map[string]interface{}{
		"total_nodes":    len(nodesMap),
		"total_edges":    len(edgeKeyMap),
		"rendered_nodes": len(filteredNodes),
		"rendered_edges": len(edgeList),
		"truncated":      truncated,
		"edge_limit":     maxEdges,
	}

	return &FlowGraph{
		Nodes: filteredNodes,
		Edges: edgeList,
		Meta:  meta,
	}
}

func resolveNodeID(account, idNumber, name string) string {
	if account != "" {
		return CleanText(account)
	}
	if idNumber != "" {
		return CleanText(idNumber)
	}
	if name != "" {
		return CleanText(name)
	}
	return "未知主体"
}

func getLabel(row StandardRow, nodeID string) string {
	if nodeID == "未知主体" {
		return "未知主体"
	}
	if row.PayerAccount != "" && CleanText(row.PayerAccount) == nodeID {
		return row.PayerName
	}
	if row.PayeeAccount != "" && CleanText(row.PayeeAccount) == nodeID {
		return row.PayeeName
	}
	if row.PayerIDNumber != "" && CleanText(row.PayerIDNumber) == nodeID {
		return row.PayerName
	}
	if row.PayeeIDNumber != "" && CleanText(row.PayeeIDNumber) == nodeID {
		return row.PayeeName
	}
	if row.PayerName != "" && CleanText(row.PayerName) == nodeID {
		return row.PayerName
	}
	if row.PayeeName != "" && CleanText(row.PayeeName) == nodeID {
		return row.PayeeName
	}
	return nodeID
}

func updateNodeIdentity(node *FlowNode, row StandardRow, nodeID string) {
	if row.PayerAccount != "" && nodeID == CleanText(row.PayerAccount) {
		if node.AccountNo == "" {
			node.AccountNo = row.PayerAccount
		}
		if node.AccountName == "" {
			node.AccountName = row.PayerName
		}
		if node.IDNumber == "" {
			node.IDNumber = row.PayerIDNumber
		}
	}
	if row.PayeeAccount != "" && nodeID == CleanText(row.PayeeAccount) {
		if node.AccountNo == "" {
			node.AccountNo = row.PayeeAccount
		}
		if node.AccountName == "" {
			node.AccountName = row.PayeeName
		}
		if node.IDNumber == "" {
			node.IDNumber = row.PayeeIDNumber
		}
	}
}
