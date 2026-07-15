import React from "react";

export default function Field({
  label,
  type = "text",
  value,
  onChange,
  placeholder,
  hint,
  children,
}) {
  return (
    <div className="mb-4">
      <label className="block text-sm text-slate-400 mb-1.5">{label}</label>
      {children ?? (
        <input
          type={type}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500 transition-colors"
        />
      )}
      {hint && <p className="text-slate-500 text-xs mt-1">{hint}</p>}
    </div>
  );
}
