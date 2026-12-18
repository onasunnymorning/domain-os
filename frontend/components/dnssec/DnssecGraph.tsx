'use client';
import React, { useCallback, useMemo } from 'react';
import { ReactFlow, Controls, Background, useNodesState, useEdgesState, BackgroundVariant, Node } from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { TerminalNode } from './TerminalNode';

interface DnssecGraphProps {
  nodes: any[];
  edges: any[];
  onNodeClick: (node: any) => void;
}

export function DnssecGraph({ nodes: initialNodes, edges: initialEdges, onNodeClick }: DnssecGraphProps) {
  const [nodes, setNodes, onNodesChange] = useNodesState(initialNodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState(initialEdges);

  // Define custom node types
  const nodeTypes = useMemo(() => ({ terminalNode: TerminalNode }), []);

  const handleNodeClick = useCallback((event: React.MouseEvent, node: Node) => {
    onNodeClick(node.data.raw);
  }, [onNodeClick]);

  return (
    <div className="w-full h-full bg-background rounded-lg overflow-hidden border border-border">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        onNodesChange={onNodesChange}
        onEdgesChange={onEdgesChange}
        onNodeClick={handleNodeClick}
        nodeTypes={nodeTypes}
        fitView
        colorMode="dark"
      >
        <Background variant={BackgroundVariant.Dots} gap={12} size={1} color="var(--outline-variant)" />
        <Controls className="!bg-surface-low !text-foreground !border-border" />
      </ReactFlow>
    </div>
  );
}
