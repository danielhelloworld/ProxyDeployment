import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button,
  Card,
  Col,
  Input,
  InputNumber,
  Modal,
  QRCode,
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
  message,
} from 'antd';
import { CopyOutlined, DeleteOutlined, QrcodeOutlined, SaveOutlined } from '@ant-design/icons';

import type { DeployExportProfile, LinkExportItem, LinkExportResponse } from '@/generated/types';
import type { InboundOption } from '@/schemas/client';
import { ClipboardManager, HttpUtil } from '@/utils';

interface Props {
  inbounds: InboundOption[];
  profiles: DeployExportProfile[];
  onRefreshProfiles: () => void;
}

const EMPTY_PROFILE: DeployExportProfile = {
  id: 0,
  name: '',
  scope: 'global',
  targetId: 0,
  overrideAddress: '',
  overridePort: 0,
  overrideSni: '',
  overrideHost: '',
  overridePath: '',
  overrideFingerprint: '',
  overrideAlpn: '',
  overrideFlow: '',
  allowInsecure: null,
  extraParams: {},
  remarkTemplate: '{{flag}} {{region}} | {{protocol}} | {{remark}}',
  isDefault: false,
  updatedAt: 0,
};

const REMARK_VARS = [
  '{{flag}}',
  '{{region}}',
  '{{regionName}}',
  '{{protocol}}',
  '{{remark}}',
  '{{email}}',
  '{{port}}',
];

export default function LinkCustomizerTab({ inbounds, profiles, onRefreshProfiles }: Props) {
  const { t } = useTranslation();
  const [editing, setEditing] = useState<DeployExportProfile>(EMPTY_PROFILE);
  const [selectedInboundId, setSelectedInboundId] = useState<number>(0);
  const [clientEmail, setClientEmail] = useState('');
  const [host, setHost] = useState('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [exported, setExported] = useState<LinkExportResponse | null>(null);
  const [qrValue, setQrValue] = useState<string | null>(null);

  const runExport = useCallback(async () => {
    setLoading(true);
    try {
      const msg = await HttpUtil.post<LinkExportResponse>(
        '/panel/api/deploy/links/export',
        {
          inboundId: selectedInboundId,
          clientEmail,
          host,
          exportProfileId: 0,
          inlineProfile: editing,
        },
        { silentSuccess: true },
      );
      if (msg?.success && msg.obj) {
        setExported(msg.obj);
      }
    } finally {
      setLoading(false);
    }
  }, [selectedInboundId, clientEmail, host, editing]);

  const saveProfile = useCallback(async () => {
    if (!editing.name.trim()) {
      message.warning(t('pages.deploy.links.nameRequired'));
      return;
    }
    setSaving(true);
    try {
      const msg = await HttpUtil.post<DeployExportProfile>(
        '/panel/api/deploy/exportProfiles',
        editing,
      );
      if (msg?.success && msg.obj) {
        setEditing(msg.obj);
        onRefreshProfiles();
      }
    } finally {
      setSaving(false);
    }
  }, [editing, onRefreshProfiles, t]);

  const deleteProfile = useCallback(
    async (id: number) => {
      const msg = await HttpUtil.post(`/panel/api/deploy/exportProfiles/del/${id}`);
      if (msg?.success) {
        if (editing.id === id) setEditing(EMPTY_PROFILE);
        onRefreshProfiles();
      }
    },
    [editing.id, onRefreshProfiles],
  );

  const copyText = useCallback(
    async (val: string) => {
      await ClipboardManager.copyText(val);
      message.success(t('copySuccess'));
    },
    [t],
  );

  return (
    <Row gutter={[16, 16]}>
      <Col xs={24} lg={10}>
        <Card
          size="small"
          title={t('pages.deploy.links.presetEditor')}
          extra={
            <Space>
              <Button size="small" onClick={() => setEditing(EMPTY_PROFILE)}>
                {t('reset')}
              </Button>
              <Button
                size="small"
                type="primary"
                icon={<SaveOutlined aria-hidden />}
                loading={saving}
                onClick={() => void saveProfile()}
              >
                {t('save')}
              </Button>
            </Space>
          }
        >
          <Space orientation="vertical" size="small" style={{ width: '100%' }}>
            <Select
              aria-label={t('pages.deploy.links.loadPreset')}
              style={{ width: '100%' }}
              placeholder={t('pages.deploy.links.loadPreset')}
              value={editing.id || undefined}
              allowClear
              onChange={(val) => {
                const found = profiles.find((p) => p.id === val);
                setEditing(found ? { ...found } : EMPTY_PROFILE);
              }}
              options={profiles.map((p) => ({
                value: p.id,
                label: p.isDefault ? `${p.name} ★` : p.name,
              }))}
            />
            {editing.id > 0 && (
              <Button
                danger
                size="small"
                icon={<DeleteOutlined aria-hidden />}
                onClick={() => void deleteProfile(editing.id)}
              >
                {t('delete')}
              </Button>
            )}
            <Input
              aria-label={t('pages.deploy.links.presetName')}
              placeholder={t('pages.deploy.links.presetName')}
              value={editing.name}
              onChange={(e) => setEditing((p) => ({ ...p, name: e.target.value }))}
            />
            <Row gutter={8}>
              <Col span={16}>
                <Input
                  aria-label={t('pages.deploy.links.overrideAddress')}
                  placeholder={t('pages.deploy.links.overrideAddress')}
                  value={editing.overrideAddress}
                  onChange={(e) => setEditing((p) => ({ ...p, overrideAddress: e.target.value }))}
                />
              </Col>
              <Col span={8}>
                <InputNumber
                  aria-label="Override port"
                  style={{ width: '100%' }}
                  placeholder="Port"
                  min={0}
                  max={65535}
                  value={editing.overridePort || null}
                  onChange={(v) => setEditing((p) => ({ ...p, overridePort: v ?? 0 }))}
                />
              </Col>
            </Row>
            <Row gutter={8}>
              <Col span={12}>
                <Input
                  aria-label="Override SNI"
                  placeholder="SNI"
                  value={editing.overrideSni}
                  onChange={(e) => setEditing((p) => ({ ...p, overrideSni: e.target.value }))}
                />
              </Col>
              <Col span={12}>
                <Input
                  aria-label="Override Host"
                  placeholder="Host / Authority"
                  value={editing.overrideHost}
                  onChange={(e) => setEditing((p) => ({ ...p, overrideHost: e.target.value }))}
                />
              </Col>
            </Row>
            <Row gutter={8}>
              <Col span={12}>
                <Input
                  aria-label="Override Path"
                  placeholder="Path / ServiceName"
                  value={editing.overridePath}
                  onChange={(e) => setEditing((p) => ({ ...p, overridePath: e.target.value }))}
                />
              </Col>
              <Col span={12}>
                <Select
                  aria-label="uTLS Fingerprint"
                  style={{ width: '100%' }}
                  placeholder="uTLS Fingerprint"
                  allowClear
                  value={editing.overrideFingerprint || undefined}
                  onChange={(v) => setEditing((p) => ({ ...p, overrideFingerprint: v ?? '' }))}
                  options={['chrome', 'firefox', 'safari', 'ios', 'randomized'].map((fp) => ({
                    value: fp,
                    label: fp,
                  }))}
                />
              </Col>
            </Row>
            <Row gutter={8}>
              <Col span={12}>
                <Input
                  aria-label="Override ALPN"
                  placeholder="ALPN (h2,http/1.1)"
                  value={editing.overrideAlpn}
                  onChange={(e) => setEditing((p) => ({ ...p, overrideAlpn: e.target.value }))}
                />
              </Col>
              <Col span={12}>
                <Input
                  aria-label="Override Flow"
                  placeholder="Flow (xtls-rprx-vision)"
                  value={editing.overrideFlow}
                  onChange={(e) => setEditing((p) => ({ ...p, overrideFlow: e.target.value }))}
                />
              </Col>
            </Row>
            <Input
              aria-label={t('pages.deploy.links.remarkTemplate')}
              placeholder={t('pages.deploy.links.remarkTemplate')}
              value={editing.remarkTemplate}
              onChange={(e) => setEditing((p) => ({ ...p, remarkTemplate: e.target.value }))}
            />
            <Space wrap size={4}>
              {REMARK_VARS.map((v) => (
                <Tag
                  key={v}
                  style={{ cursor: 'pointer' }}
                  onClick={() =>
                    setEditing((p) => ({ ...p, remarkTemplate: `${p.remarkTemplate} ${v}`.trim() }))
                  }
                >
                  {v}
                </Tag>
              ))}
            </Space>
            <Space>
              <Switch
                aria-label="Allow Insecure"
                checked={editing.allowInsecure === true}
                onChange={(checked) =>
                  setEditing((p) => ({ ...p, allowInsecure: checked ? true : null }))
                }
              />
              <Typography.Text>Allow Insecure</Typography.Text>
              <Switch
                aria-label={t('pages.deploy.links.defaultPreset')}
                checked={editing.isDefault}
                onChange={(checked) => setEditing((p) => ({ ...p, isDefault: checked }))}
              />
              <Typography.Text>{t('pages.deploy.links.defaultPreset')}</Typography.Text>
            </Space>
          </Space>
        </Card>
      </Col>

      <Col xs={24} lg={14}>
        <Card
          size="small"
          title={t('pages.deploy.links.exportPreview')}
          extra={
            <Space>
              <Button type="primary" loading={loading} onClick={() => void runExport()}>
                {t('pages.deploy.links.generateLinks')}
              </Button>
              {exported?.combinedText && (
                <Button
                  icon={<CopyOutlined aria-hidden />}
                  onClick={() => void copyText(exported.combinedText)}
                >
                  {t('pages.deploy.links.copyAll')}
                </Button>
              )}
            </Space>
          }
        >
          <Row gutter={[8, 8]} style={{ marginBottom: 12 }}>
            <Col xs={24} md={10}>
              <Select
                aria-label={t('pages.deploy.links.allInbounds')}
                style={{ width: '100%' }}
                value={selectedInboundId}
                onChange={setSelectedInboundId}
                options={[
                  { value: 0, label: t('pages.deploy.links.allInbounds') },
                  ...inbounds.map((ib) => ({
                    value: ib.id,
                    label: `${ib.remark} (${ib.protocol}:${ib.port})`,
                  })),
                ]}
              />
            </Col>
            <Col xs={12} md={7}>
              <Input
                aria-label="Client email filter"
                placeholder="Client email (optional)"
                value={clientEmail}
                onChange={(e) => setClientEmail(e.target.value)}
              />
            </Col>
            <Col xs={12} md={7}>
              <Input
                aria-label="Base host override"
                placeholder="Base host (optional)"
                value={host}
                onChange={(e) => setHost(e.target.value)}
              />
            </Col>
          </Row>

          <Table<LinkExportItem>
            size="small"
            rowKey={(r, idx) => `${r.inboundId}-${r.email}-${idx}`}
            dataSource={exported?.items ?? []}
            pagination={{ pageSize: 8 }}
            columns={[
              {
                title: t('remark'),
                dataIndex: 'remark',
                render: (val: string, row) => (
                  <Space size={4}>
                    {row.regionCode && <Tag>{row.regionCode}</Tag>}
                    <Tag color="blue">{row.protocol}</Tag>
                    <span>{val}</span>
                  </Space>
                ),
              },
              {
                title: t('pages.deploy.links.customizedLink'),
                dataIndex: 'customLink',
                ellipsis: true,
              },
              {
                title: '',
                width: 90,
                render: (_: unknown, row) => (
                  <Space size={4}>
                    <Button
                      size="small"
                      aria-label={t('copy')}
                      icon={<CopyOutlined aria-hidden />}
                      onClick={() => void copyText(row.customLink)}
                    />
                    <Button
                      size="small"
                      aria-label={t('qrCode')}
                      icon={<QrcodeOutlined aria-hidden />}
                      onClick={() => setQrValue(row.customLink)}
                    />
                  </Space>
                ),
              },
            ]}
          />
        </Card>
      </Col>

      <Modal
        open={qrValue !== null}
        onCancel={() => setQrValue(null)}
        footer={null}
        title={t('qrCode')}
        width={300}
      >
        {qrValue && (
          <div style={{ display: 'flex', justifyContent: 'center', padding: 12 }}>
            <QRCode value={qrValue} size={220} />
          </div>
        )}
      </Modal>
    </Row>
  );
}
