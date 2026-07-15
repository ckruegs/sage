import React from "react";
import { ShieldCheck, ShieldAlert, ShieldOff, Server } from "lucide-react";

const cards = [
  {
    key: "total_hosts",
    label: "Total Hosts",
    icon: Server,
    color: "sky",
    filter: "all",
  },
  {
    key: "valid",
    label: "Valid",
    icon: ShieldCheck,
    color: "emerald",
    filter: "valid",
  },
  {
    key: "expiring_soon",
    label: "Expiring Soon",
    icon: ShieldAlert,
    color: "amber",
    filter: "expiring",
  },
  {
    key: "expired",
    label: "Expired",
    icon: ShieldOff,
    color: "red",
    filter: "expired",
  },
];

const colorMap = {
  sky: {
    bg: "bg-sky-500/10",
    border: "border-sky-500/20",
    activeBorder: "border-sky-400",
    icon: "text-sky-400",
    text: "text-sky-400",
  },
  emerald: {
    bg: "bg-emerald-500/10",
    border: "border-emerald-500/20",
    activeBorder: "border-emerald-400",
    icon: "text-emerald-400",
    text: "text-emerald-400",
  },
  amber: {
    bg: "bg-amber-500/10",
    border: "border-amber-500/20",
    activeBorder: "border-amber-400",
    icon: "text-amber-400",
    text: "text-amber-400",
  },
  red: {
    bg: "bg-red-500/10",
    border: "border-red-500/20",
    activeBorder: "border-red-400",
    icon: "text-red-400",
    text: "text-red-400",
  },
};

export default function StatsCards({ stats, activeFilter, onFilter }) {
  return (
    <div className="grid grid-cols-2 lg:grid-cols-4 gap-4 mb-6">
      {cards.map(({ key, label, icon: Icon, color, filter }) => {
        const c = colorMap[color];
        const value = stats?.[key] ?? "—";
        const isActive = activeFilter === filter;
        return (
          <button
            key={key}
            onClick={() => onFilter?.(isActive ? "all" : filter)}
            className={`bg-slate-800 border rounded-xl p-4 text-left transition-all hover:scale-[1.02] active:scale-[0.98] ${
              isActive
                ? `${c.activeBorder} ring-1 ring-inset ${c.activeBorder}`
                : `${c.border} hover:border-slate-600`
            }`}
          >
            <div className="flex items-center justify-between mb-3">
              <span className="text-slate-400 text-sm">{label}</span>
              <div
                className={`w-8 h-8 ${c.bg} rounded-lg flex items-center justify-center`}
              >
                <Icon className={`w-4 h-4 ${c.icon}`} />
              </div>
            </div>
            <p className={`text-2xl font-bold ${c.text}`}>{value}</p>
          </button>
        );
      })}
    </div>
  );
}
