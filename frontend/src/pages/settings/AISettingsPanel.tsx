import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, Divider, Form, Input, message, Space, Switch, Tag } from 'antd';
import { ApiOutlined, CheckCircleOutlined, RobotOutlined, SaveOutlined } from '@ant-design/icons';
import { api } from '../../api/client';
import type { AIConfig } from '../../types/api';

const PRESETS = [
  {
    name: '通义千问 (推荐·中文PDF极强)',
    provider_name: '通义千问 DashScope',
    base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    chat_model: 'qwen-plus',
    vision_model: 'qwen-vl-max',
  },
  {
    name: 'Gemini (OpenAI 兼容)',
    provider_name: 'Google Gemini',
    base_url: 'https://generativelanguage.googleapis.com/v1beta/openai',
    chat_model: 'gemini-2.5-flash',
    vision_model: 'gemini-2.5-flash',
  },
  {
    name: 'OpenAI',
    provider_name: 'OpenAI',
    base_url: 'https://api.openai.com/v1',
    chat_model: 'gpt-4o-mini',
    vision_model: 'gpt-4o',
  },
  {
    name: 'DeepSeek',
    provider_name: 'DeepSeek',
    base_url: 'https://api.deepseek.com/v1',
    chat_model: 'deepseek-chat',
    vision_model: '',
  },
  {
    name: '硅基流动 SiliconFlow',
    provider_name: 'SiliconFlow',
    base_url: 'https://api.siliconflow.cn/v1',
    chat_model: 'Qwen/Qwen2.5-72B-Instruct',
    vision_model: 'Qwen/Qwen2.5-VL-72B-Instruct',
  },
];

export const AISettingsPanel: React.FC = () => {
  const [form] = Form.useForm();
  const [config, setConfig] = useState<AIConfig | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<{ ok: boolean; text: string } | null>(null);

  const load = async () => {
    setLoading(true);
    try {
      const res = await api.getAIConfig();
      setConfig(res);
      form.setFieldsValue({
        provider_name: res.provider_name || 'OpenAI 兼容',
        base_url: res.base_url || 'https://api.openai.com/v1',
        api_key: '',
        chat_model: res.chat_model || 'gpt-4o-mini',
        vision_model: res.vision_model || '',
        ocr_endpoint: res.ocr_endpoint || '',
        ocr_api_key: '',
        enable_ai_parse: res.enable_ai_parse ?? true,
      });
    } catch (e: any) {
      message.error(e.message || '加载 AI 配置失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const applyPreset = (p: (typeof PRESETS)[number]) => {
    form.setFieldsValue({
      provider_name: p.provider_name,
      base_url: p.base_url,
      chat_model: p.chat_model,
      vision_model: p.vision_model,
    });
    message.info(`已填充「${p.name}」参数，请填入你的 API Key 并保存`);
  };

  const handleSave = async (values: any) => {
    setSaving(true);
    try {
      await api.updateAIConfig(values);
      message.success('AI 模型配置已保存并立即生效（无需重启服务）');
      load();
    } catch (e: any) {
      message.error(e.message || '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async () => {
    const values = form.getFieldsValue();
    setTesting(true);
    setTestResult(null);
    try {
      const res = await api.testAIConfig({
        base_url: values.base_url,
        api_key: values.api_key || undefined,
        chat_model: values.chat_model,
      });
      setTestResult({
        ok: true,
        text: `连通成功！模型响应：「${res.reply}」（延迟 ${res.latency_ms} ms）`,
      });
      message.success('AI 模型连通测试通过');
    } catch (e: any) {
      setTestResult({ ok: false, text: e.message || '连通失败' });
      message.error(e.message || '连通失败');
    } finally {
      setTesting(false);
    }
  };

  return (
    <Card
      loading={loading}
      className="shadow-xs max-w-4xl"
      title={
        <Space>
          <RobotOutlined className="text-[#165DFF]" />
          <span>AI 大模型与试卷智能解析配置（OpenAI 协议兼容）</span>
        </Space>
      }
      extra={
        <Space>
          {config?.has_api_key ? (
            <Tag color="green" icon={<CheckCircleOutlined />}>
              API Key 已配置 ({config.api_key_masked})
            </Tag>
          ) : (
            <Tag color="orange">未配置 API Key</Tag>
          )}
          <Tag color={config?.pdftoppm_available ? 'blue' : 'default'}>
            PDF 转图引擎：{config?.pdftoppm_available ? '已就绪 (pdftoppm)' : '未安装'}
          </Tag>
        </Space>
      }
    >
      <Alert
        type="info"
        showIcon
        className="mb-4"
        message="配置后立即对「Word / 双栏 PDF / 拍照试卷 AI JSON 解析」、「题目知识点自动归类」及「先库后 AI 变式题生成」全局生效。解析双栏 PDF 试卷时，强烈建议 Vision Model 填写支持多模态看图的模型（如 qwen-vl-max、gemini-2.5-flash、gpt-4o）。"
      />

      <div className="mb-4">
        <div className="text-xs text-slate-500 mb-2">常用服务商一键填充模板：</div>
        <Space wrap>
          {PRESETS.map((p) => (
            <Button key={p.name} size="small" onClick={() => applyPreset(p)}>
              {p.name}
            </Button>
          ))}
        </Space>
      </div>

      <Form form={form} layout="vertical" onFinish={handleSave}>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <Form.Item name="provider_name" label="服务商备注名称">
            <Input placeholder="如 通义千问 / OpenAI / 中转站" />
          </Form.Item>
          <Form.Item name="enable_ai_parse" label="上传试卷默认启用 AI JSON 解析" valuePropName="checked">
            <Switch checkedChildren="已启用 AI 解析" unCheckedChildren="仅规则拆分" />
          </Form.Item>
        </div>

        <Form.Item
          name="base_url"
          label="API Base URL（OpenAI 兼容接口地址，不含 /chat/completions）"
          rules={[{ required: true, message: '请填写 Base URL' }]}
        >
          <Input placeholder="例如：https://dashscope.aliyuncs.com/compatible-mode/v1 或 https://api.openai.com/v1" />
        </Form.Item>

        <Form.Item
          name="api_key"
          label={
            config?.has_api_key
              ? `API Key（当前已保存 ${config.api_key_masked}，留空表示保持不变）`
              : 'API Key（必填）'
          }
          rules={config?.has_api_key ? [] : [{ required: true, message: '请填写 API Key' }]}
        >
          <Input.Password placeholder={config?.has_api_key ? '留空保持当前已保存的 API Key' : 'sk-...'} />
        </Form.Item>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <Form.Item
            name="chat_model"
            label="文本模型（Chat Model：Word 试卷解析 / 归类 / 变式题）"
            rules={[{ required: true, message: '请填写模型名称' }]}
          >
            <Input placeholder="如 qwen-plus / gemini-2.5-flash / gpt-4o-mini" />
          </Form.Item>
          <Form.Item
            name="vision_model"
            label="视觉多模态模型（Vision Model：双栏 PDF / 拍照试卷解析，留空默认复用文本模型）"
          >
            <Input placeholder="如 qwen-vl-max / gemini-2.5-flash / gpt-4o" />
          </Form.Item>
        </div>

        <Divider orientation="left" plain className="text-xs text-slate-400">
          高级可选：外部专业版面 OCR 引擎（MinerU / PaddleOCR）
        </Divider>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <Form.Item name="ocr_endpoint" label="外部 OCR 接口地址（可选）">
            <Input placeholder="留空则直接使用上方 Vision Model 解析 PDF" />
          </Form.Item>
          <Form.Item name="ocr_api_key" label="外部 OCR API Key（可选）">
            <Input.Password placeholder="留空不修改" />
          </Form.Item>
        </div>

        {testResult && (
          <Alert
            type={testResult.ok ? 'success' : 'error'}
            showIcon
            message={testResult.text}
            className="mb-4"
          />
        )}

        <Space>
          <Button type="primary" htmlType="submit" icon={<SaveOutlined />} loading={saving}>
            保存并立即生效
          </Button>
          <Button icon={<ApiOutlined />} loading={testing} onClick={handleTest}>
            测试连通性
          </Button>
        </Space>
      </Form>
    </Card>
  );
};
