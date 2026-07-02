"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Settings as SettingsIcon } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function SettingsPage() {
  return (
    <DashboardLayout title="Settings">
      <div className="space-y-8 select-none">
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">Platform Configurations</h2>
          <p className="text-body max-w-2xl">
            Configure GLM credentials, database credentials, cache expirations, and logs parameters.
          </p>
        </div>

        <Card className="h-[600px] flex flex-col justify-between">
          <CardHeader className="border-b border-slate-100 pb-4">
            <CardTitle>System Properties</CardTitle>
            <CardDescription>
              Read-only parameters loaded from local monorepo configurations.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-6">
            <div className="grid grid-cols-2 gap-6 text-sm">
              {[
                { label: "Application Name", value: "Company Brain API Monolith" },
                { label: "Environment Mode", value: "development" },
                { label: "API Base URL", value: "http://localhost:8080/api/v1" },
                { label: "Model Model Name", value: "glm-4" },
              ].map((setting, idx) => (
                <div key={idx} className="p-4 rounded-md border border-slate-200 bg-slate-50/50">
                  <span className="text-[10px] font-bold text-slate-400 uppercase tracking-wider block mb-1">
                    {setting.label}
                  </span>
                  <span className="font-semibold text-slate-700">{setting.value}</span>
                </div>
              ))}
            </div>
          </CardContent>
          <div className="p-6 bg-white border-t border-slate-100 flex justify-end">
            <Button variant="outline" size="sm" disabled className="cursor-not-allowed opacity-50">
              Save Adjustments
            </Button>
          </div>
        </Card>
      </div>
    </DashboardLayout>
  );
}
