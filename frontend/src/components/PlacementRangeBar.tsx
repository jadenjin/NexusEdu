import React from 'react';
import { Alert, Tag } from 'antd';
import type { PlacementRule } from '../types/api';

interface PlacementRangeBarProps {
  rules: PlacementRule[];
  totalScore: number;
}

export const PlacementRangeBar: React.FC<PlacementRangeBarProps> = ({ rules, totalScore }) => {
  if (!rules || rules.length === 0) {
    return <div className="text-xs text-slate-400">暂未配置分班分数段规则</div>;
  }

  const sorted = [...rules].sort((a, b) => a.min_score - b.min_score);
  const maxRef = Math.max(totalScore || 0, ...sorted.map((r) => r.max_score), 1);

  let overlapWarning = '';
  for (let i = 1; i < sorted.length; i++) {
    if (sorted[i].min_score <= sorted[i - 1].max_score) {
      overlapWarning = `区间存在重叠：${sorted[i - 1].min_score}~${sorted[i - 1].max_score} 与 ${sorted[i].min_score}~${sorted[i].max_score}`;
      break;
    }
  }

  const maxCovered = Math.max(...sorted.map((r) => r.max_score));
  const totalMismatch = totalScore > 0 && Math.abs(maxCovered - totalScore) > 0.01;

  return (
    <div className="space-y-2">
      <div className="flex w-full h-8 rounded-lg overflow-hidden border border-slate-200 bg-slate-100">
        {sorted.map((r, idx) => {
          const span = Math.max(r.max_score - r.min_score + 1, 1);
          const pct = Math.max((span / (maxRef + 1)) * 100, 12);
          return (
            <div
              key={idx}
              style={{ width: `${pct}%`, backgroundColor: r.badge_color || '#2563EB' }}
              className="flex items-center justify-center text-white text-xs font-medium px-2 truncate"
              title={`${r.class_type_name || '班型'}: ${r.min_score}~${r.max_score}分`}
            >
              {r.class_type_name || `班型#${r.class_type_id}`} ({r.min_score}~{r.max_score}分)
            </div>
          );
        })}
      </div>
      <div className="flex flex-wrap gap-1.5">
        {sorted.map((r, idx) => (
          <Tag key={idx} color={r.badge_color || '#2563EB'}>
            {r.class_type_name || `班型#${r.class_type_id}`}：{r.min_score} ~ {r.max_score} 分
          </Tag>
        ))}
      </div>
      {overlapWarning && <Alert type="error" showIcon message={overlapWarning} className="text-xs" />}
      {!overlapWarning && totalMismatch && (
        <Alert
          type="warning"
          showIcon
          message={`当前卷面总分为 ${totalScore} 分，最高分班阈值上限为 ${maxCovered} 分，请核对是否需要调整。`}
          className="text-xs"
        />
      )}
    </div>
  );
};
