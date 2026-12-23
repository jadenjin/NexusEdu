import React, { useEffect, useState } from 'react';
import {
  Button,
  Card,
  ColorPicker,
  Form,
  Input,
  InputNumber,
  message,
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
} from 'antd';
import { DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';
import type { EduClassType, EduGrade, EduSubject, SysCampus, SysUser } from '../../types/api';

export const SettingsPage: React.FC = () => {
  const { dictionaries, loadDictionaries } = useAuthStore();
  const [users, setUsers] = useState<SysUser[]>([]);

  // Campus modal state
  const [campusOpen, setCampusOpen] = useState(false);
  const [editingCampus, setEditingCampus] = useState<SysCampus | null>(null);
  const [campusForm] = Form.useForm();

  // Dict modal state (grade / subject / class_type)
  const [dictModal, setDictModal] = useState<'grade' | 'subject' | 'class_type' | null>(null);
  const [editingDict, setEditingDict] = useState<any>(null);
  const [dictForm] = Form.useForm();

  // User modal state
  const [userOpen, setUserOpen] = useState(false);
  const [editingUser, setEditingUser] = useState<SysUser | null>(null);
  const [userForm] = Form.useForm();

  const loadUsers = async () => {
    try {
      setUsers(await api.listUsers());
    } catch {}
  };

  useEffect(() => {
    loadDictionaries();
    loadUsers();
  }, []);

  // --- Campus CRUD ---
  const openCampusModal = (campus?: SysCampus) => {
    setEditingCampus(campus || null);
    if (campus) {
      campusForm.setFieldsValue({ ...campus, status: campus.status === 1 });
    } else {
      campusForm.resetFields();
      campusForm.setFieldValue('status', true);
    }
    setCampusOpen(true);
  };

  const handleSaveCampus = async (values: any) => {
    try {
      const payload = { ...values, status: values.status ? 1 : 0 };
      if (editingCampus) {
        await api.updateCampus(editingCampus.id, payload);
        message.success('校区已更新');
      } else {
        await api.createCampus(payload);
        message.success('校区已新增');
      }
      setCampusOpen(false);
      loadDictionaries();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  // --- Dictionary CRUD ---
  const openDictModal = (kind: 'grade' | 'subject' | 'class_type', item?: any) => {
    setDictModal(kind);
    setEditingDict(item || null);
    if (item) {
      dictForm.setFieldsValue(item);
    } else {
      dictForm.resetFields();
      dictForm.setFieldsValue({ sort_order: 1, badge_color: '#2563EB' });
    }
  };

  const handleSaveDict = async (values: any) => {
    try {
      if (dictModal === 'grade') {
        if (editingDict) await api.updateGrade(editingDict.id, values);
        else await api.createGrade(values);
      } else if (dictModal === 'subject') {
        if (editingDict) await api.updateSubject(editingDict.id, values);
        else await api.createSubject(values);
      } else if (dictModal === 'class_type') {
        const badge_color =
          typeof values.badge_color === 'string'
            ? values.badge_color
            : values.badge_color?.toHexString?.() || '#2563EB';
        const payload = { ...values, badge_color };
        if (editingDict) await api.updateClassType(editingDict.id, payload);
        else await api.createClassType(payload);
      }
      message.success(editingDict ? '字典项已更新' : '字典项已新增');
      setDictModal(null);
      loadDictionaries();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  // --- User CRUD ---
  const openUserModal = (u?: SysUser) => {
    setEditingUser(u || null);
    if (u) {
      userForm.setFieldsValue({
        username: u.username,
        real_name: u.real_name,
        role: u.role,
        phone: u.phone,
        status: u.status === 1,
        password: '',
      });
    } else {
      userForm.resetFields();
      userForm.setFieldsValue({ role: 'teacher', status: true });
    }
    setUserOpen(true);
  };

  const handleSaveUser = async (values: any) => {
    try {
      const payload = { ...values, status: values.status ? 1 : 0 };
      if (editingUser) {
        if (!payload.password) delete payload.password;
        await api.updateUser(editingUser.id, payload);
        message.success('账号信息已更新');
      } else {
        await api.createUser(payload);
        message.success('用户账号已创建');
      }
      setUserOpen(false);
      loadUsers();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  return (
    <Card className="shadow-xs">
      <Tabs
        items={[
          {
            key: 'campuses',
            label: '校区管理（诊断端固定选项）',
            children: (
              <div className="space-y-3">
                <Button type="primary" icon={<PlusOutlined />} onClick={() => openCampusModal()}>
                  新增校区
                </Button>
                <Table
                  rowKey="id"
                  dataSource={dictionaries.campuses}
                  pagination={false}
                  columns={[
                    { title: '校区名称', dataIndex: 'name', render: (v) => <span className="font-medium">{v}</span> },
                    { title: '编码', dataIndex: 'code', render: (v) => <Tag>{v}</Tag> },
                    { title: '地址', dataIndex: 'address' },
                    {
                      title: '状态',
                      dataIndex: 'status',
                      width: 90,
                      render: (v) => <Tag color={v === 1 ? 'green' : 'default'}>{v === 1 ? '启用' : '停用'}</Tag>,
                    },
                    {
                      title: '操作',
                      width: 150,
                      render: (_, row: SysCampus) => (
                        <Space size="small">
                          <Button size="small" type="link" icon={<EditOutlined />} onClick={() => openCampusModal(row)}>
                            编辑
                          </Button>
                          <Popconfirm
                            title={`确认删除校区「${row.name}」？`}
                            onConfirm={async () => {
                              try {
                                await api.deleteCampus(row.id);
                                message.success('校区已删除');
                                loadDictionaries();
                              } catch (e: any) {
                                message.error(e.message);
                              }
                            }}
                          >
                            <Button size="small" type="link" danger icon={<DeleteOutlined />}>
                              删除
                            </Button>
                          </Popconfirm>
                        </Space>
                      ),
                    },
                  ]}
                />
              </div>
            ),
          },
          {
            key: 'dicts',
            label: '基础教学字典（年级 / 科目 / 班型）',
            children: (
              <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
                <Card
                  size="small"
                  title="年级字典"
                  extra={
                    <Button size="small" type="primary" ghost icon={<PlusOutlined />} onClick={() => openDictModal('grade')}>
                      新增
                    </Button>
                  }
                >
                  <div className="divide-y divide-slate-100">
                    {dictionaries.grades.map((g: EduGrade) => (
                      <div key={g.id} className="py-2 flex items-center justify-between text-sm">
                        <span>
                          {g.name} <span className="text-xs text-slate-400">(#{g.sort_order})</span>
                        </span>
                        <Space size={2}>
                          <Button size="small" type="text" icon={<EditOutlined />} onClick={() => openDictModal('grade', g)} />
                          <Popconfirm
                            title={`确认删除年级「${g.name}」？`}
                            onConfirm={async () => {
                              try {
                                await api.deleteGrade(g.id);
                                message.success('已删除');
                                loadDictionaries();
                              } catch (e: any) {
                                message.error(e.message);
                              }
                            }}
                          >
                            <Button size="small" type="text" danger icon={<DeleteOutlined />} />
                          </Popconfirm>
                        </Space>
                      </div>
                    ))}
                  </div>
                </Card>

                <Card
                  size="small"
                  title="科目字典"
                  extra={
                    <Button size="small" type="primary" ghost icon={<PlusOutlined />} onClick={() => openDictModal('subject')}>
                      新增
                    </Button>
                  }
                >
                  <div className="divide-y divide-slate-100">
                    {dictionaries.subjects.map((s: EduSubject) => (
                      <div key={s.id} className="py-2 flex items-center justify-between text-sm">
                        <Tag color="blue" className="m-0">
                          {s.name}
                        </Tag>
                        <Space size={2}>
                          <Button size="small" type="text" icon={<EditOutlined />} onClick={() => openDictModal('subject', s)} />
                          <Popconfirm
                            title={`确认删除科目「${s.name}」？`}
                            onConfirm={async () => {
                              try {
                                await api.deleteSubject(s.id);
                                message.success('已删除');
                                loadDictionaries();
                              } catch (e: any) {
                                message.error(e.message);
                              }
                            }}
                          >
                            <Button size="small" type="text" danger icon={<DeleteOutlined />} />
                          </Popconfirm>
                        </Space>
                      </div>
                    ))}
                  </div>
                </Card>

                <Card
                  size="small"
                  title="班型字典（平级挂载）"
                  extra={
                    <Button size="small" type="primary" ghost icon={<PlusOutlined />} onClick={() => openDictModal('class_type')}>
                      新增
                    </Button>
                  }
                >
                  <div className="divide-y divide-slate-100">
                    {dictionaries.class_types.map((ct: EduClassType) => (
                      <div key={ct.id} className="py-2 flex items-center justify-between gap-2 text-sm">
                        <div className="min-w-0">
                          <Tag color={ct.badge_color}>{ct.name}</Tag>
                          <div className="text-xs text-slate-400 truncate mt-0.5">{ct.description || ct.code}</div>
                        </div>
                        <Space size={2} className="shrink-0">
                          <Button size="small" type="text" icon={<EditOutlined />} onClick={() => openDictModal('class_type', ct)} />
                          <Popconfirm
                            title={`确认删除班型「${ct.name}」？`}
                            onConfirm={async () => {
                              try {
                                await api.deleteClassType(ct.id);
                                message.success('已删除');
                                loadDictionaries();
                              } catch (e: any) {
                                message.error(e.message);
                              }
                            }}
                          >
                            <Button size="small" type="text" danger icon={<DeleteOutlined />} />
                          </Popconfirm>
                        </Space>
                      </div>
                    ))}
                  </div>
                </Card>
              </div>
            ),
          },
          {
            key: 'users',
            label: '用户账号与角色管理',
            children: (
              <div className="space-y-3">
                <Button type="primary" icon={<PlusOutlined />} onClick={() => openUserModal()}>
                  创建账号并分配角色
                </Button>
                <Table
                  rowKey="id"
                  dataSource={users}
                  pagination={false}
                  columns={[
                    { title: '账号', dataIndex: 'username' },
                    { title: '姓名', dataIndex: 'real_name' },
                    {
                      title: '角色',
                      dataIndex: 'role',
                      render: (r) => {
                        const map: Record<string, [string, string]> = {
                          admin: ['管理员', 'purple'],
                          teacher: ['教研老师（跨校区共享）', 'blue'],
                          consultant: ['课程顾问（报告查看）', 'green'],
                        };
                        const [label, color] = map[r] || [r, 'default'];
                        return <Tag color={color}>{label}</Tag>;
                      },
                    },
                    { title: '联系电话', dataIndex: 'phone' },
                    {
                      title: '状态',
                      dataIndex: 'status',
                      width: 80,
                      render: (v) => <Tag color={v === 1 ? 'green' : 'default'}>{v === 1 ? '正常' : '停用'}</Tag>,
                    },
                    {
                      title: '操作',
                      width: 150,
                      render: (_, row: SysUser) => (
                        <Space size="small">
                          <Button size="small" type="link" icon={<EditOutlined />} onClick={() => openUserModal(row)}>
                            编辑
                          </Button>
                          <Popconfirm
                            title={`确认删除账号「${row.username}」？`}
                            onConfirm={async () => {
                              try {
                                await api.deleteUser(row.id);
                                message.success('账号已删除');
                                loadUsers();
                              } catch (e: any) {
                                message.error(e.message);
                              }
                            }}
                          >
                            <Button size="small" type="link" danger icon={<DeleteOutlined />}>
                              删除
                            </Button>
                          </Popconfirm>
                        </Space>
                      ),
                    },
                  ]}
                />
              </div>
            ),
          },
        ]}
      />

      {/* Campus Create/Edit Modal */}
      <Modal
        open={campusOpen}
        title={editingCampus ? '编辑校区' : '新增校区'}
        onCancel={() => setCampusOpen(false)}
        onOk={() => campusForm.submit()}
      >
        <Form form={campusForm} layout="vertical" onFinish={handleSaveCampus}>
          <Form.Item name="name" label="校区名称" rules={[{ required: true, message: '请输入校区名称' }]}>
            <Input placeholder="例如：西城金融街校区" />
          </Form.Item>
          <Form.Item name="code" label="校区编码" rules={[{ required: true, message: '请输入唯一编码' }]}>
            <Input placeholder="例如：XC" />
          </Form.Item>
          <Form.Item name="address" label="校区地址">
            <Input />
          </Form.Item>
          <Form.Item name="status" label="启用状态" valuePropName="checked">
            <Switch checkedChildren="启用" unCheckedChildren="停用" />
          </Form.Item>
        </Form>
      </Modal>

      {/* Grade / Subject / ClassType Create/Edit Modal */}
      <Modal
        open={!!dictModal}
        title={`${editingDict ? '编辑' : '新增'}${dictModal === 'grade' ? '年级' : dictModal === 'subject' ? '科目' : '班型'}`}
        onCancel={() => setDictModal(null)}
        onOk={() => dictForm.submit()}
      >
        <Form form={dictForm} layout="vertical" onFinish={handleSaveDict}>
          <Form.Item name="name" label="名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="sort_order" label="排序号">
            <InputNumber min={0} className="w-full" />
          </Form.Item>
          {dictModal === 'class_type' && (
            <>
              <Form.Item name="code" label="班型编码">
                <Input placeholder="例如：ELITE" />
              </Form.Item>
              <Form.Item name="badge_color" label="徽章颜色">
                <ColorPicker />
              </Form.Item>
              <Form.Item name="description" label="班型说明">
                <Input placeholder="如 拔尖培优与思维拓展" />
              </Form.Item>
            </>
          )}
        </Form>
      </Modal>

      {/* User Create/Edit Modal */}
      <Modal
        open={userOpen}
        title={editingUser ? `编辑账号：${editingUser.username}` : '创建系统账号'}
        onCancel={() => setUserOpen(false)}
        onOk={() => userForm.submit()}
      >
        <Form form={userForm} layout="vertical" onFinish={handleSaveUser}>
          {!editingUser && (
            <Form.Item name="username" label="登录账号" rules={[{ required: true, message: '请输入登录账号' }]}>
              <Input />
            </Form.Item>
          )}
          <Form.Item
            name="password"
            label={editingUser ? '重置密码（留空不修改）' : '初始密码'}
            rules={editingUser ? [] : [{ required: true, message: '请输入初始密码' }]}
          >
            <Input.Password placeholder={editingUser ? '留空保持原密码不变' : '请输入密码'} />
          </Form.Item>
          <Form.Item name="real_name" label="真实姓名" rules={[{ required: true, message: '请输入姓名' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="role" label="分配角色" rules={[{ required: true }]}>
            <Select
              options={[
                { value: 'admin', label: '管理员 (Admin)' },
                { value: 'teacher', label: '教研老师 (Teacher - 跨校区共享)' },
                { value: 'consultant', label: '课程顾问 (Consultant - 报告查看)' },
              ]}
            />
          </Form.Item>
          <Form.Item name="phone" label="手机号">
            <Input />
          </Form.Item>
          {editingUser && (
            <Form.Item name="status" label="账号状态" valuePropName="checked">
              <Switch checkedChildren="正常" unCheckedChildren="停用" />
            </Form.Item>
          )}
        </Form>
      </Modal>
    </Card>
  );
};
