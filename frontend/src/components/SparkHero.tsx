import React from 'react';
import mascotImg from '../assets/mascot-384.webp';

interface SparkHeroProps {
  title: string;
  subtitle: string;
  actions?: React.ReactNode;
}

export const SparkHero: React.FC<SparkHeroProps> = ({ title, subtitle, actions }) => {
  return (
    <div className="spark-hero rounded-[20px] px-7 sm:px-9 py-7 text-white flex items-center justify-between gap-6 relative overflow-hidden">
      <div className="relative z-10 min-w-0">
        <h1 className="text-2xl sm:text-[26px] font-bold tracking-tight m-0 text-white">{title}</h1>
        <p className="text-sm text-purple-100/90 mt-2 mb-0 leading-relaxed">{subtitle}</p>
        {actions && <div className="mt-4 flex flex-wrap gap-2.5">{actions}</div>}
      </div>

      {/* Spark Diagnostic System mascot logo */}
      <div className="hidden sm:flex items-center justify-center shrink-0 relative z-10 select-none">
        <img
          src={mascotImg}
          alt="星火诊断系统"
          className="w-[88px] h-[88px] object-contain drop-shadow-[0_6px_14px_rgba(0,0,0,0.22)]"
        />
      </div>
    </div>
  );
};
