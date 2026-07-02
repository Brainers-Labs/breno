"use client";

import React from "react";
import { EmptyState } from "../ui/empty-state";
import { Share2 } from "lucide-react";
import { Button } from "../ui/button";

export const GraphCanvas: React.FC = () => {
  return (
    <div className="w-full h-full flex flex-col items-center justify-center p-6 bg-slate-50/50 rounded-lg">
      <EmptyState
        title="Knowledge Canvas Ready"
        description="React Flow visual structures stub is ready. Extracted nodes and relationships will render dynamically once document ingestion parses entities."
        icon={<Share2 size={36} className="text-slate-300 animate-pulse" />}
        action={
          <Button variant="primary" size="sm" disabled className="cursor-not-allowed opacity-50">
            Refresh Canvas Nodes
          </Button>
        }
      />
    </div>
  );
};
export default GraphCanvas;
