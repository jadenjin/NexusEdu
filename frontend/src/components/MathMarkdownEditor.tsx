import React, { useRef, useState } from 'react';
import { Button, Input, message, Space, Tooltip } from 'antd';
import { EyeOutlined, PictureOutlined } from '@ant-design/icons';
import { api } from '../api/client';
import { MathRenderer } from './MathRenderer';

interface MathMarkdownEditorProps {
  value?: string;
  onChange?: (val: string) => void;
  placeholder?: string;
  rows?: number;
}

export const MathMarkdownEditor: React.FC<MathMarkdownEditorProps> = ({
  value = '',
  onChange,
  placeholder = '支持 Markdown、LaTeX 公式（如 $9+7=16$），可直接 Ctrl+V 粘贴截图上传配图...',
  rows = 4,
}) => {
  const [showPreview, setShowPreview] = useState(true);
  const [uploading, setUploading] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const insertAtEnd = (snippet: string) => {
    const next = value ? `${value}\n${snippet}` : snippet;
    onChange?.(next);
  };

  const handleImageFile = async (file: File) => {
    setUploading(true);
    try {
      const asset = await api.uploadImage(file);
      insertAtEnd(`![配图](${asset.url})`);
      message.success('图片已上传并插入');
    } catch (e: any) {
      message.error(e.message || '图片上传失败');
    } finally {
      setUploading(false);
    }
  };

  const handlePaste: React.ClipboardEventHandler<HTMLTextAreaElement> = async (e) => {
    const items = e.clipboardData?.items;
    if (!items) return;
    for (const item of Array.from(items)) {
      if (item.type.startsWith('image/')) {
        e.preventDefault();
        const file = item.getAsFile();
        if (file) await handleImageFile(file);
        return;
      }
    }
  };

  return (
    <div className="border border-slate-200 rounded-lg overflow-hidden bg-white">
      <div className="flex items-center justify-between px-3 py-1.5 bg-slate-50 border-b border-slate-200">
        <Space size="small">
          <Tooltip title="上传题目配图（也支持在输入框内 Ctrl+V 直接粘贴截图）">
            <Button
              size="small"
              icon={<PictureOutlined />}
              loading={uploading}
              onClick={() => fileInputRef.current?.click()}
            >
              插入图片
            </Button>
          </Tooltip>
          <Button size="small" onClick={() => insertAtEnd('$x^2 + y^2 = z^2$')}>
            插入公式
          </Button>
          <input
            ref={fileInputRef}
            type="file"
            accept="image/*"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) handleImageFile(f);
              e.target.value = '';
            }}
          />
        </Space>
        <Button
          size="small"
          type={showPreview ? 'primary' : 'default'}
          ghost={showPreview}
          icon={<EyeOutlined />}
          onClick={() => setShowPreview(!showPreview)}
        >
          {showPreview ? '隐藏预览' : '实时预览'}
        </Button>
      </div>
      <div className={showPreview ? 'grid grid-cols-1 md:grid-cols-2 divide-y md:divide-y-0 md:divide-x divide-slate-200' : ''}>
        <Input.TextArea
          variant="borderless"
          rows={rows}
          value={value}
          onChange={(e) => onChange?.(e.target.value)}
          onPaste={handlePaste}
          placeholder={placeholder}
          className="font-mono text-sm"
        />
        {showPreview && (
          <div className="p-3 bg-slate-50/40 min-h-[100px] max-h-[260px] overflow-y-auto text-sm">
            {value ? <MathRenderer content={value} /> : <span className="text-slate-400">公式与图片预览区...</span>}
          </div>
        )}
      </div>
    </div>
  );
};
