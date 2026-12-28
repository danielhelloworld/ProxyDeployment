import { useCallback, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Divider,
  Input,
  InputNumber,
  QRCode,
  Row,
  Select,
  Space,
  Steps,
  Tag,
  Typography,
  message,
} from 'antd';
import {
  CheckCircleOutlined,
  CopyOutlined,
  RadarChartOutlined,
  RocketOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons';

import type {
  DeployExportProfile,
  EnvironmentProbe,
  RegionPreset,
  WizardDeployRequest,
  WizardDeployResult,
  WizardProtocolGuide,
} from '@/generated/types';
import type { NodeRecord } from '@/api/queries/useNodesQuery';
import { ClipboardManager, HttpUtil } from '@/utils';

interface Props {
  guides: WizardProtocolGuide[];
  regions: RegionPreset[];
  nodes: NodeRecord[];
  exportProfiles: DeployExportProfile[];
  onDeployed: () => void;
}

const DEFAULT_REQ: WizardDeployRequest = {
  protocolSlug: 'vless-reality',
  nodeId: null,
  regionCode: 'JP',
  remark: '',
  listen: '',
  port: 0,
  clientEmail: '',
  clientTotalGB: 0,
  clientExpiryDays: 0,
  clientLimitIp: 0,
  network: 'tcp',
  domain: '',
  tlsMode: 'reality',
  certFile: '',
  keyFile: '',
  realityDest: '',
  realityServerNames: [],
  realityFingerprint: 'chrome',
  wsPath: '/ws',
  xhttpPath: '/xhttp',
  grpcServiceName: 'grpc',
  hysteriaObfsPassword: '',
  hysteriaUpMbps: 100,
  hysteriaDownMbps: 200,
  ssMethod: '2022-blake3-aes-128-gcm',
  shareAddress: '',
  exportProfileId: 0,
  saveBlueprintName: '',
};

export default function ProtocolWizardTab({
  guides,
  regions,
  nodes,
  exportProfiles,
  onDeployed,
}: Props) {
  const { t } = useTranslation();
  const [step, setStep] = useState(0);
  const [req, setReq] = useState<WizardDeployRequest>(DEFAULT_REQ);
  const [probe, setProbe] = useState<EnvironmentProbe | null>(null);
  const [probing, setProbing] = useState(false);
  const [deploying, setDeploying] = useState(false);
  const [result, setResult] = useState<WizardDeployResult | null>(null);

  const activeGuide = useMemo(
    () => guides.find((g) => g.slug === req.protocolSlug) ?? guides[0],
    [guides, req.protocolSlug],
  );
  const activeRegion = useMemo(
    () => regions.find((r) => r.code === req.regionCode) ?? regions[0],
    [regions, req.regionCode],
  );

  const selectProtocol = useCallback((guide: WizardProtocolGuide) => {
    setReq((prev) => ({
      ...prev,
      protocolSlug: guide.slug,
      network: guide.defaultNetwork,
      port: prev.port || guide.defaultPort,
      tlsMode: guide.tlsModes[0] || 'none',
    }));
  }, []);

  const runProbe = useCallback(
    async (scanReality: boolean) => {
      setProbing(true);
      try {
        const msg = await HttpUtil.post<EnvironmentProbe>(
          '/panel/api/deploy/probe',
          {
            regionCode: req.regionCode,
            domain: req.domain,
            preferredPort: req.port || activeGuide?.defaultPort || 443,
            scanReality,
            targets: activeRegion?.realityTargets ?? [],
          },
          { silentSuccess: true },
        );
        if (msg?.success && msg.obj) {
          setProbe(msg.obj);
          setReq((prev) => ({
            ...prev,
            port: prev.port > 0 ? prev.port : msg.obj!.suggestedPort,
            regionCode: prev.regionCode || msg.obj!.suggestedRegion.code,
          }));
          message.success(t('pages.deploy.wizard.probeDone'));
        }
      } finally {
        setProbing(false);
      }
    },
    [req.regionCode, req.domain, req.port, activeGuide, activeRegion, t],
  );

  const executeDeploy = useCallback(async () => {
    setDeploying(true);
    try {
      const msg = await HttpUtil.post<WizardDeployResult>('/panel/api/deploy/wizard/deploy', req);
      if (msg?.success && msg.obj) {
        setResult(msg.obj);
        setStep(3);
        onDeployed();
      }
    } finally {
      setDeploying(false);
    }
  }, [req, onDeployed]);

  const copyText = useCallback(
    async (text: string) => {
      await ClipboardManager.copyText(text);
      message.success(t('copySuccess'));
    },
    [t],
  );

  const isReality = req.protocolSlug === 'vless-reality';
  const isTLSProtocol =
    req.protocolSlug === 'vless-tls' ||
    req.protocolSlug === 'trojan-tls' ||
    req.protocolSlug === 'hysteria2' ||
    req.protocolSlug === 'tuic';

  return (
    <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
      <Steps
        current={step}
        onChange={(next) => {
          if (next < 3 || result) setStep(next);
        }}
        items={[
          { title: t('pages.deploy.wizard.step1') },
          { title: t('pages.deploy.wizard.step2') },
          { title: t('pages.deploy.wizard.step3') },
          { title: t('pages.deploy.wizard.step4') },
        ]}
      />

      {step === 0 && (
        <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
          <Card size="small" title={t('pages.deploy.wizard.targetAndRegion')}>
            <Row gutter={[16, 12]}>
              <Col xs={24} md={12}>
                <Typography.Text strong>{t('pages.deploy.wizard.targetNode')}</Typography.Text>
                <Select
                  aria-label={t('pages.deploy.wizard.targetNode')}
                  style={{ width: '100%', marginTop: 6 }}
                  value={req.nodeId ?? 0}
                  onChange={(val) => setReq((p) => ({ ...p, nodeId: val === 0 ? null : val }))}
                  options={[
                    { value: 0, label: t('pages.deploy.wizard.localNode') },
                    ...nodes.map((n) => ({
                      value: n.id,
                      label: `${n.name} (${n.address}:${n.port})`,
                    })),
                  ]}
                />
              </Col>
              <Col xs={24} md={12}>
                <Typography.Text strong>{t('pages.deploy.wizard.vpsRegion')}</Typography.Text>
                <Select
                  aria-label={t('pages.deploy.wizard.vpsRegion')}
                  style={{ width: '100%', marginTop: 6 }}
                  value={req.regionCode}
                  onChange={(val) => setReq((p) => ({ ...p, regionCode: val }))}
                  options={regions.map((r) => ({
                    value: r.code,
                    label: `${r.flag} ${r.name} (${r.code}) - ${r.lineProfile}`,
                  }))}
                />
              </Col>
            </Row>
            {activeRegion && (
              <Alert
                style={{ marginTop: 12 }}
                type="info"
                showIcon
                title={`${activeRegion.flag} ${activeRegion.name}: ${activeRegion.description}`}
              />
            )}
          </Card>

          <Row gutter={[12, 12]}>
            {guides.map((guide) => {
              const selected = guide.slug === req.protocolSlug;
              const recommended = activeRegion?.recommendedProtocols?.includes(guide.slug);
              return (
                <Col xs={24} md={12} lg={8} key={guide.slug}>
                  <Card
                    hoverable
                    size="small"
                    onClick={() => selectProtocol(guide)}
                    style={{
                      height: '100%',
                      borderColor: selected ? 'var(--ant-color-primary)' : undefined,
                      borderWidth: selected ? 2 : 1,
                    }}
                    title={
                      <Space wrap>
                        <span>{guide.name}</span>
                        <Tag color={guide.requiresDomain ? 'gold' : 'green'}>{guide.badge}</Tag>
                        {recommended && (
                          <Tag color="blue">{t('pages.deploy.wizard.recommended')}</Tag>
                        )}
                      </Space>
                    }
                  >
                    <Typography.Paragraph style={{ marginBottom: 8 }}>
                      {guide.summary}
                    </Typography.Paragraph>
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {guide.bestFor}
                    </Typography.Text>
                  </Card>
                </Col>
              );
            })}
          </Row>

          <Space>
            <Button type="primary" onClick={() => setStep(1)}>
              {t('pages.deploy.wizard.nextStep')}
            </Button>
          </Space>
        </Space>
      )}

      {step === 1 && (
        <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
          <Card
            size="small"
            title={t('pages.deploy.wizard.preflightTitle')}
            extra={
              <Space>
                <Button
                  icon={<RadarChartOutlined aria-hidden />}
                  loading={probing}
                  onClick={() => void runProbe(false)}
                >
                  {t('pages.deploy.wizard.runProbe')}
                </Button>
                {isReality && (
                  <Button
                    icon={<SafetyCertificateOutlined aria-hidden />}
                    loading={probing}
                    onClick={() => void runProbe(true)}
                  >
                    {t('pages.deploy.wizard.scanReality')}
                  </Button>
                )}
              </Space>
            }
          >
            <Row gutter={[16, 12]}>
              <Col xs={24} md={8}>
                <Typography.Text strong>{t('pages.deploy.wizard.port')}</Typography.Text>
                <InputNumber
                  aria-label={t('pages.deploy.wizard.port')}
                  style={{ width: '100%', marginTop: 6 }}
                  min={0}
                  max={65535}
                  value={req.port}
                  onChange={(v) => setReq((p) => ({ ...p, port: v ?? 0 }))}
                />
              </Col>
              <Col xs={24} md={8}>
                <Typography.Text strong>{t('pages.deploy.wizard.network')}</Typography.Text>
                <Select
                  aria-label={t('pages.deploy.wizard.network')}
                  style={{ width: '100%', marginTop: 6 }}
                  value={req.network}
                  onChange={(v) => setReq((p) => ({ ...p, network: v }))}
                  options={
                    isReality
                      ? [
                          { value: 'tcp', label: 'TCP (Vision)' },
                          { value: 'xhttp', label: 'XHTTP' },
                          { value: 'grpc', label: 'gRPC' },
                        ]
                      : req.protocolSlug === 'vless-tls'
                        ? [
                            { value: 'xhttp', label: 'XHTTP' },
                            { value: 'ws', label: 'WebSocket (WS)' },
                            { value: 'grpc', label: 'gRPC' },
                          ]
                        : req.protocolSlug === 'trojan-tls'
                          ? [
                              { value: 'tcp', label: 'TCP' },
                              { value: 'ws', label: 'WebSocket (WS)' },
                              { value: 'grpc', label: 'gRPC' },
                            ]
                          : [{ value: req.network, label: req.network.toUpperCase() }]
                  }
                />
              </Col>
              <Col xs={24} md={8}>
                <Typography.Text strong>{t('pages.deploy.wizard.remark')}</Typography.Text>
                <Input
                  aria-label={t('pages.deploy.wizard.remark')}
                  style={{ marginTop: 6 }}
                  placeholder={`${activeRegion?.defaultRemarkPrefix ?? 'VPS'}-${req.protocolSlug.toUpperCase()}`}
                  value={req.remark}
                  onChange={(e) => setReq((p) => ({ ...p, remark: e.target.value }))}
                />
              </Col>

              {isReality && (
                <>
                  <Col xs={24} md={12}>
                    <Typography.Text strong>REALITY Target (Dest)</Typography.Text>
                    <Input
                      aria-label="REALITY Target"
                      style={{ marginTop: 6 }}
                      placeholder={activeRegion?.realityTargets?.[0] ?? 'www.microsoft.com:443'}
                      value={req.realityDest}
                      onChange={(e) => setReq((p) => ({ ...p, realityDest: e.target.value }))}
                    />
                  </Col>
                  <Col xs={24} md={12}>
                    <Typography.Text strong>uTLS Fingerprint</Typography.Text>
                    <Select
                      aria-label="uTLS Fingerprint"
                      style={{ width: '100%', marginTop: 6 }}
                      value={req.realityFingerprint}
                      onChange={(v) => setReq((p) => ({ ...p, realityFingerprint: v }))}
                      options={[
                        { value: 'chrome', label: 'chrome' },
                        { value: 'firefox', label: 'firefox' },
                        { value: 'safari', label: 'safari' },
                        { value: 'randomized', label: 'randomized' },
                      ]}
                    />
                  </Col>
                </>
              )}

              {isTLSProtocol && (
                <>
                  <Col xs={24} md={12}>
                    <Typography.Text strong>
                      {t('pages.deploy.wizard.domainOptional')}
                    </Typography.Text>
                    <Input
                      aria-label={t('pages.deploy.wizard.domainOptional')}
                      style={{ marginTop: 6 }}
                      placeholder="node.example.com"
                      value={req.domain}
                      onChange={(e) => setReq((p) => ({ ...p, domain: e.target.value }))}
                    />
                  </Col>
                  <Col xs={24} md={12}>
                    <Typography.Text strong>{t('pages.deploy.wizard.tlsMode')}</Typography.Text>
                    <Select
                      aria-label={t('pages.deploy.wizard.tlsMode')}
                      style={{ width: '100%', marginTop: 6 }}
                      value={req.tlsMode}
                      onChange={(v) => setReq((p) => ({ ...p, tlsMode: v }))}
                      options={[
                        { value: 'self_signed', label: t('pages.deploy.wizard.tlsSelfSigned') },
                        { value: 'panel_cert', label: t('pages.deploy.wizard.tlsPanelCert') },
                        { value: 'existing_cert', label: t('pages.deploy.wizard.tlsExistingCert') },
                      ]}
                    />
                  </Col>
                  {req.tlsMode === 'existing_cert' && (
                    <>
                      <Col xs={24} md={12}>
                        <Input
                          aria-label="Certificate file path"
                          placeholder="/root/cert/fullchain.pem"
                          value={req.certFile}
                          onChange={(e) => setReq((p) => ({ ...p, certFile: e.target.value }))}
                        />
                      </Col>
                      <Col xs={24} md={12}>
                        <Input
                          aria-label="Private key file path"
                          placeholder="/root/cert/privkey.pem"
                          value={req.keyFile}
                          onChange={(e) => setReq((p) => ({ ...p, keyFile: e.target.value }))}
                        />
                      </Col>
                    </>
                  )}
                </>
              )}

              {req.protocolSlug === 'hysteria2' && (
                <>
                  <Col xs={24} md={8}>
                    <Typography.Text strong>Salamander Obfs Password</Typography.Text>
                    <Input
                      aria-label="Salamander Obfs Password"
                      style={{ marginTop: 6 }}
                      placeholder="optional"
                      value={req.hysteriaObfsPassword}
                      onChange={(e) =>
                        setReq((p) => ({ ...p, hysteriaObfsPassword: e.target.value }))
                      }
                    />
                  </Col>
                  <Col xs={12} md={8}>
                    <Typography.Text strong>Up (Mbps)</Typography.Text>
                    <InputNumber
                      aria-label="Up Mbps"
                      style={{ width: '100%', marginTop: 6 }}
                      min={1}
                      value={req.hysteriaUpMbps}
                      onChange={(v) => setReq((p) => ({ ...p, hysteriaUpMbps: v ?? 100 }))}
                    />
                  </Col>
                  <Col xs={12} md={8}>
                    <Typography.Text strong>Down (Mbps)</Typography.Text>
                    <InputNumber
                      aria-label="Down Mbps"
                      style={{ width: '100%', marginTop: 6 }}
                      min={1}
                      value={req.hysteriaDownMbps}
                      onChange={(v) => setReq((p) => ({ ...p, hysteriaDownMbps: v ?? 200 }))}
                    />
                  </Col>
                </>
              )}

              {req.protocolSlug === 'shadowsocks-2022' && (
                <Col xs={24} md={12}>
                  <Typography.Text strong>SS-2022 Cipher</Typography.Text>
                  <Select
                    aria-label="Shadowsocks 2022 Cipher"
                    style={{ width: '100%', marginTop: 6 }}
                    value={req.ssMethod}
                    onChange={(v) => setReq((p) => ({ ...p, ssMethod: v }))}
                    options={[
                      { value: '2022-blake3-aes-128-gcm', label: '2022-blake3-aes-128-gcm' },
                      { value: '2022-blake3-aes-256-gcm', label: '2022-blake3-aes-256-gcm' },
                      {
                        value: '2022-blake3-chacha20-poly1305',
                        label: '2022-blake3-chacha20-poly1305',
                      },
                    ]}
                  />
                </Col>
              )}
            </Row>

            {probe && (
              <div style={{ marginTop: 14 }}>
                <Descriptions size="small" bordered column={{ xs: 1, md: 3 }}>
                  <Descriptions.Item label="Deploy Mode">
                    <Tag color="geekblue">{probe.deployMode}</Tag>
                  </Descriptions.Item>
                  <Descriptions.Item label="Public IP">
                    {probe.publicIpv4 || probe.publicIpv6 || '-'}
                  </Descriptions.Item>
                  <Descriptions.Item label={t('pages.deploy.wizard.suggestedPort')}>
                    {probe.suggestedPort}
                  </Descriptions.Item>
                </Descriptions>
                {probe.domainCheck && (
                  <Alert
                    style={{ marginTop: 8 }}
                    type={probe.domainCheck.readyForHttp01 ? 'success' : 'warning'}
                    showIcon
                    title={probe.domainCheck.message}
                  />
                )}
                {probe.realityScan && probe.realityScan.length > 0 && (
                  <Space wrap style={{ marginTop: 8 }}>
                    {probe.realityScan.map((item) => (
                      <Tag
                        key={item.target}
                        color={item.feasible ? 'green' : 'red'}
                        style={{ cursor: 'pointer' }}
                        onClick={() =>
                          setReq((p) => ({
                            ...p,
                            realityDest: item.target,
                            realityServerNames: item.host ? [item.host] : [],
                          }))
                        }
                      >
                        {item.target} ({item.latencyMs}ms)
                      </Tag>
                    ))}
                  </Space>
                )}
              </div>
            )}
          </Card>

          <Space>
            <Button onClick={() => setStep(0)}>{t('pages.deploy.wizard.prevStep')}</Button>
            <Button type="primary" onClick={() => setStep(2)}>
              {t('pages.deploy.wizard.nextStep')}
            </Button>
          </Space>
        </Space>
      )}

      {step === 2 && (
        <Space orientation="vertical" size="middle" style={{ width: '100%' }}>
          <Card size="small" title={t('pages.deploy.wizard.clientAndExport')}>
            <Row gutter={[16, 12]}>
              <Col xs={24} md={8}>
                <Typography.Text strong>{t('pages.deploy.wizard.clientEmail')}</Typography.Text>
                <Input
                  aria-label={t('pages.deploy.wizard.clientEmail')}
                  style={{ marginTop: 6 }}
                  placeholder={t('pages.deploy.wizard.autoGenerate')}
                  value={req.clientEmail}
                  onChange={(e) => setReq((p) => ({ ...p, clientEmail: e.target.value }))}
                />
              </Col>
              <Col xs={8} md={5}>
                <Typography.Text strong>Quota (GB)</Typography.Text>
                <InputNumber
                  aria-label="Quota GB"
                  style={{ width: '100%', marginTop: 6 }}
                  min={0}
                  value={req.clientTotalGB}
                  onChange={(v) => setReq((p) => ({ ...p, clientTotalGB: v ?? 0 }))}
                />
              </Col>
              <Col xs={8} md={5}>
                <Typography.Text strong>Expiry (Days)</Typography.Text>
                <InputNumber
                  aria-label="Expiry Days"
                  style={{ width: '100%', marginTop: 6 }}
                  min={0}
                  value={req.clientExpiryDays}
                  onChange={(v) => setReq((p) => ({ ...p, clientExpiryDays: v ?? 0 }))}
                />
              </Col>
              <Col xs={8} md={6}>
                <Typography.Text strong>IP Limit</Typography.Text>
                <InputNumber
                  aria-label="IP Limit"
                  style={{ width: '100%', marginTop: 6 }}
                  min={0}
                  value={req.clientLimitIp}
                  onChange={(v) => setReq((p) => ({ ...p, clientLimitIp: v ?? 0 }))}
                />
              </Col>
              <Col xs={24} md={8}>
                <Typography.Text strong>{t('pages.deploy.wizard.shareAddress')}</Typography.Text>
                <Input
                  aria-label={t('pages.deploy.wizard.shareAddress')}
                  style={{ marginTop: 6 }}
                  placeholder="optional IP / domain"
                  value={req.shareAddress}
                  onChange={(e) => setReq((p) => ({ ...p, shareAddress: e.target.value }))}
                />
              </Col>
              <Col xs={24} md={8}>
                <Typography.Text strong>{t('pages.deploy.wizard.exportPreset')}</Typography.Text>
                <Select
                  aria-label={t('pages.deploy.wizard.exportPreset')}
                  style={{ width: '100%', marginTop: 6 }}
                  value={req.exportProfileId}
                  onChange={(v) => setReq((p) => ({ ...p, exportProfileId: v }))}
                  options={[
                    { value: 0, label: t('none') },
                    ...exportProfiles.map((p) => ({ value: p.id, label: p.name })),
                  ]}
                />
              </Col>
              <Col xs={24} md={8}>
                <Typography.Text strong>{t('pages.deploy.wizard.saveBlueprint')}</Typography.Text>
                <Input
                  aria-label={t('pages.deploy.wizard.saveBlueprint')}
                  style={{ marginTop: 6 }}
                  placeholder="optional blueprint name"
                  value={req.saveBlueprintName}
                  onChange={(e) => setReq((p) => ({ ...p, saveBlueprintName: e.target.value }))}
                />
              </Col>
            </Row>
          </Card>

          <Space>
            <Button onClick={() => setStep(1)}>{t('pages.deploy.wizard.prevStep')}</Button>
            <Button
              type="primary"
              icon={<RocketOutlined aria-hidden />}
              loading={deploying}
              onClick={() => void executeDeploy()}
            >
              {t('pages.deploy.wizard.deployNow')}
            </Button>
          </Space>
        </Space>
      )}

      {step === 3 && result && (
        <Card
          size="small"
          title={
            <Space>
              <CheckCircleOutlined aria-hidden style={{ color: '#52c41a' }} />
              <span>{t('pages.deploy.wizard.deploySuccess')}</span>
            </Space>
          }
          extra={
            <Button
              onClick={() => {
                setResult(null);
                setStep(0);
              }}
            >
              {t('pages.deploy.wizard.deployAnother')}
            </Button>
          }
        >
          {result.warnings?.map((w, idx) => (
            <Alert key={idx} type="warning" showIcon title={w} style={{ marginBottom: 8 }} />
          ))}
          <Descriptions size="small" bordered column={{ xs: 1, md: 3 }}>
            <Descriptions.Item label="Inbound">
              {result.inbound?.remark} (#{result.inbound?.id})
            </Descriptions.Item>
            <Descriptions.Item label="Port">{result.inbound?.port}</Descriptions.Item>
            <Descriptions.Item label="Client">{result.clientEmail}</Descriptions.Item>
          </Descriptions>

          <Divider />
          <Row gutter={[16, 16]}>
            <Col xs={24} md={16}>
              <Typography.Text strong>{t('pages.deploy.wizard.exportedLinks')}</Typography.Text>
              {(result.customLinks?.length ? result.customLinks : result.rawLinks).map((lnk, i) => (
                <Space.Compact key={i} style={{ width: '100%', marginTop: 8 }}>
                  <Input aria-label={t('pages.deploy.wizard.exportedLinks')} value={lnk} readOnly />
                  <Button icon={<CopyOutlined aria-hidden />} onClick={() => void copyText(lnk)}>
                    {t('copy')}
                  </Button>
                </Space.Compact>
              ))}
              {result.nextSteps?.length > 0 && (
                <Alert
                  style={{ marginTop: 12 }}
                  type="info"
                  showIcon
                  title={result.nextSteps.join(' ')}
                />
              )}
            </Col>
            <Col xs={24} md={8} style={{ textAlign: 'center' }}>
              {(result.customLinks?.[0] || result.rawLinks?.[0]) && (
                <QRCode value={result.customLinks?.[0] || result.rawLinks?.[0]} size={180} />
              )}
            </Col>
          </Row>
        </Card>
      )}
    </Space>
  );
}
