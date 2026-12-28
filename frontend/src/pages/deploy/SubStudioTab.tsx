import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button,
  Card,
  Col,
  Input,
  Row,
  Segmented,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from 'antd';
import { CopyOutlined, DeleteOutlined, DownloadOutlined, SaveOutlined } from '@ant-design/icons';

import type {
  DeployExportProfile,
  DeploySubProfile,
  RegionPreset,
  SubRenderResult,
} from '@/generated/types';
import { ClipboardManager, HttpUtil } from '@/utils';
import { selectTagRender } from '@/components/form';

interface Props {
  profiles: DeploySubProfile[];
  exportProfiles: DeployExportProfile[];
  regions: RegionPreset[];
  onRefreshProfiles: () => void;
}

const EMPTY_SUB: DeploySubProfile = {
  id: 0,
  name: '',
  shareToken: '',
  enabled: true,
  defaultTarget: 'mihomo',
  includeNodeIds: [],
  includeRegions: [],
  includeProtocols: [],
  clientEmail: '',
  exportProfileId: 0,
  groupByRegion: true,
  groupByProtocol: false,
  enableAutoTest: true,
  enableFallback: true,
  routingMode: 'bypass_cn',
  testUrl: 'https://www.gstatic.com/generate_204',
  testInterval: 300,
  customRules: [],
  updatedAt: 0,
};

const TARGET_OPTIONS = [
  { value: 'mihomo', label: 'Clash / Mihomo' },
  { value: 'singbox', label: 'sing-box JSON' },
  { value: 'shadowrocket', label: 'Shadowrocket' },
  { value: 'surge', label: 'Surge' },
  { value: 'v2ray', label: 'v2rayN Base64' },
  { value: 'uri', label: 'Raw URIs' },
];

export default function SubStudioTab({
  profiles,
  exportProfiles,
  regions,
  onRefreshProfiles,
}: Props) {
  const { t } = useTranslation();
  const [editing, setEditing] = useState<DeploySubProfile>(EMPTY_SUB);
  const [target, setTarget] = useState<string>('mihomo');
  const [rendered, setRendered] = useState<SubRenderResult | null>(null);
  const [rendering, setRendering] = useState(false);
  const [saving, setSaving] = useState(false);

  const renderConfig = useCallback(
    async (nextTarget?: string) => {
      const effectiveTarget = nextTarget ?? target;
      setRendering(true);
      try {
        const msg = await HttpUtil.post<SubRenderResult>(
          '/panel/api/deploy/sub/render',
          {
            profileId: 0,
            inlineProfile: editing,
            target: effectiveTarget,
            exportProfileId: editing.exportProfileId,
            host: '',
          },
          { silentSuccess: true },
        );
        if (msg?.success && msg.obj) {
          setRendered(msg.obj);
        }
      } finally {
        setRendering(false);
      }
    },
    [editing, target],
  );

  const saveProfile = useCallback(async () => {
    if (!editing.name.trim()) {
      message.warning(t('pages.deploy.sub.nameRequired'));
      return;
    }
    setSaving(true);
    try {
      const msg = await HttpUtil.post<DeploySubProfile>('/panel/api/deploy/subProfiles', editing);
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
      const msg = await HttpUtil.post(`/panel/api/deploy/subProfiles/del/${id}`);
      if (msg?.success) {
        if (editing.id === id) setEditing(EMPTY_SUB);
        onRefreshProfiles();
      }
    },
    [editing.id, onRefreshProfiles],
  );

  const publicShareURL = editing.shareToken
    ? `${window.location.origin}${(window.X_UI_BASE_PATH || '/').replace(/\/+$/, '')}/deploy/sub/${editing.shareToken}?target=${target}`
    : '';

  const downloadFile = useCallback(() => {
    if (!rendered) return;
    const blob = new Blob([rendered.content], { type: rendered.contentType });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = rendered.filename;
    a.click();
    URL.revokeObjectURL(url);
  }, [rendered]);

  return (
    <Row gutter={[16, 16]}>
      <Col xs={24} lg={10}>
        <Card
          size="small"
          title={t('pages.deploy.sub.profileEditor')}
          extra={
            <Space>
              <Button size="small" onClick={() => setEditing(EMPTY_SUB)}>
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
              aria-label={t('pages.deploy.sub.loadProfile')}
              style={{ width: '100%' }}
              placeholder={t('pages.deploy.sub.loadProfile')}
              value={editing.id || undefined}
              allowClear
              onChange={(id) => {
                const found = profiles.find((p) => p.id === id);
                if (found) {
                  setEditing({ ...found });
                  setTarget(found.defaultTarget || 'mihomo');
                } else {
                  setEditing(EMPTY_SUB);
                }
              }}
              options={profiles.map((p) => ({ value: p.id, label: p.name }))}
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
              aria-label={t('pages.deploy.sub.profileName')}
              placeholder={t('pages.deploy.sub.profileName')}
              value={editing.name}
              onChange={(e) => setEditing((p) => ({ ...p, name: e.target.value }))}
            />
            <Select
              aria-label={t('pages.deploy.sub.filterRegions')}
              mode="multiple"
              tagRender={selectTagRender}
              style={{ width: '100%' }}
              placeholder={t('pages.deploy.sub.filterRegions')}
              value={editing.includeRegions}
              onChange={(v) => setEditing((p) => ({ ...p, includeRegions: v }))}
              options={regions.map((r) => ({ value: r.code, label: `${r.flag} ${r.name}` }))}
            />
            <Select
              aria-label={t('pages.deploy.sub.filterProtocols')}
              mode="multiple"
              tagRender={selectTagRender}
              style={{ width: '100%' }}
              placeholder={t('pages.deploy.sub.filterProtocols')}
              value={editing.includeProtocols}
              onChange={(v) => setEditing((p) => ({ ...p, includeProtocols: v }))}
              options={['vless', 'vmess', 'trojan', 'shadowsocks', 'hysteria', 'tuic'].map((p) => ({
                value: p,
                label: p.toUpperCase(),
              }))}
            />
            <Row gutter={8}>
              <Col span={12}>
                <Select
                  aria-label="Routing mode"
                  style={{ width: '100%' }}
                  value={editing.routingMode}
                  onChange={(v) => setEditing((p) => ({ ...p, routingMode: v }))}
                  options={[
                    { value: 'bypass_cn', label: 'Bypass CN + LAN' },
                    { value: 'global', label: 'Global Proxy' },
                    { value: 'minimal', label: 'Minimal LAN Direct' },
                  ]}
                />
              </Col>
              <Col span={12}>
                <Select
                  aria-label={t('pages.deploy.sub.noExportPreset')}
                  style={{ width: '100%' }}
                  value={editing.exportProfileId}
                  onChange={(v) => setEditing((p) => ({ ...p, exportProfileId: v }))}
                  options={[
                    { value: 0, label: t('pages.deploy.sub.noExportPreset') },
                    ...exportProfiles.map((e) => ({ value: e.id, label: e.name })),
                  ]}
                />
              </Col>
            </Row>
            <Space wrap>
              <Switch
                aria-label={t('pages.deploy.sub.groupByRegion')}
                checked={editing.groupByRegion}
                onChange={(v) => setEditing((p) => ({ ...p, groupByRegion: v }))}
              />
              <span>{t('pages.deploy.sub.groupByRegion')}</span>
              <Switch
                aria-label={t('pages.deploy.sub.groupByProtocol')}
                checked={editing.groupByProtocol}
                onChange={(v) => setEditing((p) => ({ ...p, groupByProtocol: v }))}
              />
              <span>{t('pages.deploy.sub.groupByProtocol')}</span>
            </Space>
            <Space wrap>
              <Switch
                aria-label="Auto URL-Test"
                checked={editing.enableAutoTest}
                onChange={(v) => setEditing((p) => ({ ...p, enableAutoTest: v }))}
              />
              <span>Auto URL-Test</span>
              <Switch
                aria-label="Fallback"
                checked={editing.enableFallback}
                onChange={(v) => setEditing((p) => ({ ...p, enableFallback: v }))}
              />
              <span>Fallback</span>
            </Space>
            {publicShareURL && (
              <div>
                <Typography.Text strong>{t('pages.deploy.sub.shareUrl')}</Typography.Text>
                <Space.Compact style={{ width: '100%', marginTop: 4 }}>
                  <Input
                    aria-label={t('pages.deploy.sub.shareUrl')}
                    readOnly
                    value={publicShareURL}
                  />
                  <Button
                    aria-label={t('copy')}
                    icon={<CopyOutlined aria-hidden />}
                    onClick={async () => {
                      await ClipboardManager.copyText(publicShareURL);
                      message.success(t('copySuccess'));
                    }}
                  />
                </Space.Compact>
              </div>
            )}
          </Space>
        </Card>
      </Col>

      <Col xs={24} lg={14}>
        <Card
          size="small"
          title={t('pages.deploy.sub.previewTitle')}
          extra={
            <Space>
              <Button type="primary" loading={rendering} onClick={() => void renderConfig()}>
                {t('pages.deploy.sub.generate')}
              </Button>
              {rendered && (
                <>
                  <Button
                    icon={<CopyOutlined aria-hidden />}
                    onClick={async () => {
                      await ClipboardManager.copyText(rendered.content);
                      message.success(t('copySuccess'));
                    }}
                  >
                    {t('copy')}
                  </Button>
                  <Button icon={<DownloadOutlined aria-hidden />} onClick={downloadFile}>
                    {t('download')}
                  </Button>
                </>
              )}
            </Space>
          }
        >
          <Segmented
            block
            style={{ marginBottom: 12 }}
            value={target}
            options={TARGET_OPTIONS}
            onChange={(val) => {
              const str = String(val);
              setTarget(str);
              setEditing((p) => ({ ...p, defaultTarget: str }));
              void renderConfig(str);
            }}
          />

          {rendered && (
            <Space wrap style={{ marginBottom: 8 }}>
              <Tag color="green">Nodes: {rendered.nodeCount}</Tag>
              <Tag color="blue">Groups: {rendered.groupCount}</Tag>
              {rendered.groups?.map((g) => (
                <Tag key={g}>{g}</Tag>
              ))}
            </Space>
          )}

          <Input.TextArea
            aria-label={t('pages.deploy.sub.previewTitle')}
            rows={18}
            readOnly
            value={rendered?.content ?? ''}
            placeholder={t('pages.deploy.sub.previewPlaceholder')}
            style={{ fontFamily: 'monospace', fontSize: 12 }}
          />
        </Card>
      </Col>
    </Row>
  );
}
