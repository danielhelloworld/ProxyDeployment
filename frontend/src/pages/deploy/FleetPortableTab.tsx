import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Card,
  Col,
  Divider,
  Input,
  InputNumber,
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
  message,
} from 'antd';
import {
  CloudUploadOutlined,
  CopyOutlined,
  DownloadOutlined,
  KeyOutlined,
  SendOutlined,
  StopOutlined,
} from '@ant-design/icons';

import type {
  BootstrapTokenCreateResponse,
  BundleImportReport,
  DeployBlueprint,
  DeployBootstrapToken,
  DeployNodeMeta,
  FleetDispatchNodeResult,
  FleetDispatchResponse,
  PortableBundle,
  RegionPreset,
} from '@/generated/types';
import type { NodeRecord } from '@/api/queries/useNodesQuery';
import { ClipboardManager, HttpUtil } from '@/utils';
import { selectTagRender } from '@/components/form';

interface Props {
  regions: RegionPreset[];
  nodes: NodeRecord[];
  nodeMetas: DeployNodeMeta[];
  blueprints: DeployBlueprint[];
  tokens: DeployBootstrapToken[];
  onRefreshAll: () => void;
}

export default function FleetPortableTab({
  regions,
  nodes,
  nodeMetas,
  blueprints,
  tokens,
  onRefreshAll,
}: Props) {
  const { t } = useTranslation();

  // Region metadata editor state
  const [metaNodeId, setMetaNodeId] = useState<number>(0);
  const [metaRegion, setMetaRegion] = useState<string>('JP');
  const [metaIsp, setMetaIsp] = useState<string>('');
  const [metaIpv4, setMetaIpv4] = useState<string>('');
  const [metaDomain, setMetaDomain] = useState<string>('');

  // Remote agent enrollment state
  const [tokenName, setTokenName] = useState('');
  const [tokenRegion, setTokenRegion] = useState('JP');
  const [tokenMaxUses, setTokenMaxUses] = useState(1);
  const [tokenTtl, setTokenTtl] = useState(60);
  const [minted, setMinted] = useState<BootstrapTokenCreateResponse | null>(null);

  // Batch blueprint dispatch state
  const [blueprintId, setBlueprintId] = useState<number>(0);
  const [targetNodeIds, setTargetNodeIds] = useState<number[]>([]);
  const [targetRegions, setTargetRegions] = useState<string[]>([]);
  const [includeLocal, setIncludeLocal] = useState(false);
  const [dispatching, setDispatching] = useState(false);
  const [dispatchRes, setDispatchRes] = useState<FleetDispatchResponse | null>(null);

  // Portable bundle import/export state
  const [bundleJson, setBundleJson] = useState('');
  const [bundleOverwrite, setBundleOverwrite] = useState(true);

  const saveMeta = useCallback(async () => {
    const preset = regions.find((r) => r.code === metaRegion);
    const msg = await HttpUtil.post<DeployNodeMeta>('/panel/api/deploy/nodeMeta', {
      nodeId: metaNodeId,
      regionCode: metaRegion,
      regionName: preset?.name ?? metaRegion,
      countryFlag: preset?.flag ?? '🌐',
      isp: metaIsp,
      lineType: preset?.lineProfile ?? 'balanced',
      publicIpv4: metaIpv4,
      publicIpv6: '',
      tags: [],
      defaultDomain: metaDomain,
    });
    if (msg?.success) onRefreshAll();
  }, [metaNodeId, metaRegion, metaIsp, metaIpv4, metaDomain, regions, onRefreshAll]);

  const mintToken = useCallback(async () => {
    const msg = await HttpUtil.post<BootstrapTokenCreateResponse>(
      '/panel/api/deploy/bootstrapTokens',
      {
        name: tokenName || `agent-${tokenRegion.toLowerCase()}`,
        regionCode: tokenRegion,
        maxUses: tokenMaxUses,
        ttlMinutes: tokenTtl,
        tags: [],
        masterUrl: `${window.location.origin}${(window.X_UI_BASE_PATH || '/').replace(/\/+$/, '')}`,
      },
    );
    if (msg?.success && msg.obj) {
      setMinted(msg.obj);
      onRefreshAll();
    }
  }, [tokenName, tokenRegion, tokenMaxUses, tokenTtl, onRefreshAll]);

  const revokeToken = useCallback(
    async (id: number) => {
      const msg = await HttpUtil.post(`/panel/api/deploy/bootstrapTokens/revoke/${id}`);
      if (msg?.success) onRefreshAll();
    },
    [onRefreshAll],
  );

  const runDispatch = useCallback(
    async (dryRun: boolean) => {
      if (!blueprintId) {
        message.warning(t('pages.deploy.fleet.selectBlueprintFirst'));
        return;
      }
      setDispatching(true);
      try {
        const msg = await HttpUtil.post<FleetDispatchResponse>('/panel/api/deploy/fleet/dispatch', {
          blueprintId,
          nodeIds: targetNodeIds,
          regionCodes: targetRegions,
          includeLocal,
          dryRun,
        });
        if (msg?.success && msg.obj) {
          setDispatchRes(msg.obj);
          if (!dryRun) onRefreshAll();
        }
      } finally {
        setDispatching(false);
      }
    },
    [blueprintId, targetNodeIds, targetRegions, includeLocal, onRefreshAll, t],
  );

  const exportBundle = useCallback(async () => {
    const msg = await HttpUtil.get<PortableBundle>('/panel/api/deploy/bundle/export', undefined, {
      silentSuccess: true,
    });
    if (msg?.success && msg.obj) {
      const text = JSON.stringify(msg.obj, null, 2);
      setBundleJson(text);
      const blob = new Blob([text], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `3x-ui-deploy-bundle-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
    }
  }, []);

  const importBundle = useCallback(async () => {
    try {
      const parsed = JSON.parse(bundleJson) as PortableBundle;
      const msg = await HttpUtil.post<BundleImportReport>('/panel/api/deploy/bundle/import', {
        bundle: parsed,
        overwrite: bundleOverwrite,
      });
      if (msg?.success) onRefreshAll();
    } catch {
      message.error(t('pages.deploy.fleet.invalidBundleJson'));
    }
  }, [bundleJson, bundleOverwrite, onRefreshAll, t]);

  return (
    <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
      <Row gutter={[16, 16]}>
        <Col xs={24} lg={12}>
          <Card size="small" title={t('pages.deploy.fleet.regionMetadata')}>
            <Row gutter={[8, 8]} style={{ marginBottom: 12 }}>
              <Col span={12}>
                <Select
                  aria-label={t('pages.deploy.wizard.targetNode')}
                  style={{ width: '100%' }}
                  value={metaNodeId}
                  onChange={(id) => {
                    setMetaNodeId(id);
                    const found = nodeMetas.find((m) => m.nodeId === id);
                    if (found) {
                      setMetaRegion(found.regionCode || 'OTHER');
                      setMetaIsp(found.isp || '');
                      setMetaIpv4(found.publicIpv4 || '');
                      setMetaDomain(found.defaultDomain || '');
                    }
                  }}
                  options={[
                    { value: 0, label: t('pages.deploy.wizard.localNode') },
                    ...nodes.map((n) => ({ value: n.id, label: `${n.name} (${n.address})` })),
                  ]}
                />
              </Col>
              <Col span={12}>
                <Select
                  aria-label={t('pages.deploy.wizard.vpsRegion')}
                  style={{ width: '100%' }}
                  value={metaRegion}
                  onChange={setMetaRegion}
                  options={regions.map((r) => ({
                    value: r.code,
                    label: `${r.flag} ${r.name} (${r.code})`,
                  }))}
                />
              </Col>
              <Col span={8}>
                <Input
                  aria-label="ISP"
                  placeholder="ISP (IIJ/CN2)"
                  value={metaIsp}
                  onChange={(e) => setMetaIsp(e.target.value)}
                />
              </Col>
              <Col span={8}>
                <Input
                  aria-label="Public IPv4"
                  placeholder="Public IPv4"
                  value={metaIpv4}
                  onChange={(e) => setMetaIpv4(e.target.value)}
                />
              </Col>
              <Col span={8}>
                <Input
                  aria-label="Default domain"
                  placeholder="Domain (optional)"
                  value={metaDomain}
                  onChange={(e) => setMetaDomain(e.target.value)}
                />
              </Col>
            </Row>
            <Button type="primary" size="small" onClick={() => void saveMeta()}>
              {t('save')}
            </Button>
            <Divider style={{ margin: '12px 0' }} />
            <Table<DeployNodeMeta>
              size="small"
              rowKey="nodeId"
              pagination={false}
              dataSource={nodeMetas}
              columns={[
                {
                  title: 'Node',
                  dataIndex: 'nodeId',
                  render: (id: number) =>
                    id === 0 ? 'Local' : (nodes.find((n) => n.id === id)?.name ?? `#${id}`),
                },
                {
                  title: t('pages.deploy.wizard.vpsRegion'),
                  render: (_: unknown, row) => (
                    <Tag color="blue">
                      {row.countryFlag} {row.regionCode}
                    </Tag>
                  ),
                },
                {
                  title: 'IP / Domain',
                  render: (_: unknown, r) => r.defaultDomain || r.publicIpv4 || '-',
                },
              ]}
            />
          </Card>
        </Col>

        <Col xs={24} lg={12}>
          <Card size="small" title={t('pages.deploy.fleet.remoteEnrollment')}>
            <Row gutter={[8, 8]}>
              <Col span={10}>
                <Input
                  aria-label="Bootstrap token label"
                  placeholder="Token label"
                  value={tokenName}
                  onChange={(e) => setTokenName(e.target.value)}
                />
              </Col>
              <Col span={6}>
                <Select
                  aria-label="Bootstrap token region"
                  style={{ width: '100%' }}
                  value={tokenRegion}
                  onChange={setTokenRegion}
                  options={regions.map((r) => ({ value: r.code, label: `${r.flag} ${r.code}` }))}
                />
              </Col>
              <Col span={4}>
                <InputNumber
                  aria-label="Max uses"
                  style={{ width: '100%' }}
                  min={1}
                  value={tokenMaxUses}
                  onChange={(v) => setTokenMaxUses(v ?? 1)}
                />
              </Col>
              <Col span={4}>
                <InputNumber
                  aria-label="TTL minutes"
                  style={{ width: '100%' }}
                  min={5}
                  value={tokenTtl}
                  onChange={(v) => setTokenTtl(v ?? 60)}
                />
              </Col>
            </Row>
            <Button
              style={{ marginTop: 8 }}
              type="primary"
              icon={<KeyOutlined aria-hidden />}
              onClick={() => void mintToken()}
            >
              {t('pages.deploy.fleet.mintJoinToken')}
            </Button>

            {minted && (
              <Alert
                style={{ marginTop: 12 }}
                type="success"
                showIcon
                title={t('pages.deploy.fleet.joinCmdReady')}
                description={
                  <Space.Compact style={{ width: '100%', marginTop: 6 }}>
                    <Input
                      aria-label={t('pages.deploy.fleet.joinCmdReady')}
                      readOnly
                      value={minted.installCommand}
                    />
                    <Button
                      icon={<CopyOutlined aria-hidden />}
                      onClick={async () => {
                        await ClipboardManager.copyText(minted.installCommand);
                        message.success(t('copySuccess'));
                      }}
                    >
                      {t('copy')}
                    </Button>
                  </Space.Compact>
                }
              />
            )}

            <Divider style={{ margin: '12px 0' }} />
            <Table<DeployBootstrapToken>
              size="small"
              rowKey="id"
              pagination={{ pageSize: 4 }}
              dataSource={tokens}
              columns={[
                { title: 'Name', dataIndex: 'name' },
                { title: 'Region', dataIndex: 'regionCode', render: (c: string) => <Tag>{c}</Tag> },
                {
                  title: 'Uses',
                  render: (_: unknown, row) => `${row.usedCount}/${row.maxUses}`,
                },
                {
                  title: t('status'),
                  dataIndex: 'enabled',
                  render: (ok: boolean) => (
                    <Tag color={ok ? 'green' : 'default'}>{ok ? t('enabled') : t('disabled')}</Tag>
                  ),
                },
                {
                  title: '',
                  width: 60,
                  render: (_: unknown, row) =>
                    row.enabled && (
                      <Button
                        size="small"
                        danger
                        aria-label={t('remove')}
                        icon={<StopOutlined aria-hidden />}
                        onClick={() => void revokeToken(row.id)}
                      />
                    ),
                },
              ]}
            />
          </Card>
        </Col>
      </Row>

      <Card size="small" title={t('pages.deploy.fleet.batchDispatch')}>
        <Row gutter={[12, 12]}>
          <Col xs={24} md={8}>
            <Select
              aria-label={t('pages.deploy.fleet.selectBlueprint')}
              style={{ width: '100%' }}
              placeholder={t('pages.deploy.fleet.selectBlueprint')}
              value={blueprintId || undefined}
              onChange={setBlueprintId}
              options={blueprints.map((bp) => ({
                value: bp.id,
                label: `${bp.name} (${bp.protocol})`,
              }))}
            />
          </Col>
          <Col xs={24} md={8}>
            <Select
              aria-label={t('pages.deploy.fleet.selectNodes')}
              mode="multiple"
              tagRender={selectTagRender}
              style={{ width: '100%' }}
              placeholder={t('pages.deploy.fleet.selectNodes')}
              value={targetNodeIds}
              onChange={setTargetNodeIds}
              options={nodes.map((n) => ({ value: n.id, label: `${n.name} (${n.address})` }))}
            />
          </Col>
          <Col xs={24} md={8}>
            <Select
              aria-label={t('pages.deploy.sub.filterRegions')}
              mode="multiple"
              tagRender={selectTagRender}
              style={{ width: '100%' }}
              placeholder={t('pages.deploy.sub.filterRegions')}
              value={targetRegions}
              onChange={setTargetRegions}
              options={regions.map((r) => ({ value: r.code, label: `${r.flag} ${r.name}` }))}
            />
          </Col>
        </Row>
        <Space style={{ marginTop: 12 }} wrap>
          <Switch
            aria-label={t('pages.deploy.fleet.includeLocal')}
            checked={includeLocal}
            onChange={setIncludeLocal}
          />
          <span>{t('pages.deploy.fleet.includeLocal')}</span>
          <Button loading={dispatching} onClick={() => void runDispatch(true)}>
            {t('pages.deploy.fleet.dryRun')}
          </Button>
          <Button
            type="primary"
            icon={<SendOutlined aria-hidden />}
            loading={dispatching}
            onClick={() => void runDispatch(false)}
          >
            {t('pages.deploy.fleet.dispatchNow')}
          </Button>
        </Space>

        {dispatchRes && (
          <Table<FleetDispatchNodeResult>
            style={{ marginTop: 12 }}
            size="small"
            rowKey={(r) => `${r.nodeId}-${r.nodeName}`}
            pagination={false}
            dataSource={dispatchRes.results}
            columns={[
              { title: 'Node', dataIndex: 'nodeName' },
              { title: 'Region', dataIndex: 'regionCode', render: (c: string) => <Tag>{c}</Tag> },
              {
                title: t('status'),
                dataIndex: 'status',
                render: (s: string) => (
                  <Tag color={s === 'applied' ? 'green' : s === 'planned' ? 'blue' : 'red'}>
                    {s}
                  </Tag>
                ),
              },
              { title: 'Inbound ID', dataIndex: 'inboundId' },
              { title: 'Error', dataIndex: 'error' },
            ]}
          />
        )}
      </Card>

      <Card
        size="small"
        title={t('pages.deploy.fleet.portableBundle')}
        extra={
          <Space>
            <Button icon={<DownloadOutlined aria-hidden />} onClick={() => void exportBundle()}>
              {t('pages.deploy.fleet.exportBundle')}
            </Button>
            <Switch
              aria-label={t('pages.deploy.fleet.overwrite')}
              checked={bundleOverwrite}
              onChange={setBundleOverwrite}
            />
            <Typography.Text>{t('pages.deploy.fleet.overwrite')}</Typography.Text>
            <Button
              type="primary"
              icon={<CloudUploadOutlined aria-hidden />}
              onClick={() => void importBundle()}
            >
              {t('pages.deploy.fleet.importBundle')}
            </Button>
          </Space>
        }
      >
        <Input.TextArea
          aria-label={t('pages.deploy.fleet.portableBundle')}
          rows={8}
          value={bundleJson}
          onChange={(e) => setBundleJson(e.target.value)}
          placeholder={t('pages.deploy.fleet.bundlePlaceholder')}
          style={{ fontFamily: 'monospace', fontSize: 12 }}
        />
      </Card>
    </Space>
  );
}
