import { useCallback, useEffect, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ConfigProvider, Layout, Spin, Tabs, Typography, message } from 'antd';
import { ClusterOutlined, LinkOutlined, RocketOutlined, ShareAltOutlined } from '@ant-design/icons';

import { useTheme } from '@/hooks/useTheme';
import { useInboundOptions } from '@/api/queries/useInboundOptions';
import { useNodeOverviewQuery } from '@/api/queries/useNodesQuery';
import AppSidebar from '@/layouts/AppSidebar';
import { setMessageInstance } from '@/utils/messageBus';
import { HttpUtil } from '@/utils';
import type {
  DeployBlueprint,
  DeployBootstrapToken,
  DeployExportProfile,
  DeployNodeMeta,
  DeploySubProfile,
  RegionPreset,
  WizardProtocolGuide,
} from '@/generated/types';
import ProtocolWizardTab from './ProtocolWizardTab';
import LinkCustomizerTab from './LinkCustomizerTab';
import SubStudioTab from './SubStudioTab';
import FleetPortableTab from './FleetPortableTab';

export default function DeployPage() {
  const { t } = useTranslation();
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const queryClient = useQueryClient();
  const [messageApi, messageContextHolder] = message.useMessage();
  useEffect(() => {
    setMessageInstance(messageApi);
  }, [messageApi]);

  const { data: inboundOptions = [] } = useInboundOptions();
  const { nodes } = useNodeOverviewQuery();

  const { data: guides = [], isLoading: loadingGuides } = useQuery({
    queryKey: ['deploy', 'guides'],
    queryFn: async () => {
      const msg = await HttpUtil.get<WizardProtocolGuide[]>('/panel/api/deploy/guides', undefined, {
        silentSuccess: true,
      });
      return msg?.obj ?? [];
    },
  });

  const { data: regions = [] } = useQuery({
    queryKey: ['deploy', 'regions'],
    queryFn: async () => {
      const msg = await HttpUtil.get<RegionPreset[]>('/panel/api/deploy/regions', undefined, {
        silentSuccess: true,
      });
      return msg?.obj ?? [];
    },
  });

  const { data: exportProfiles = [] } = useQuery({
    queryKey: ['deploy', 'exportProfiles'],
    queryFn: async () => {
      const msg = await HttpUtil.get<DeployExportProfile[]>(
        '/panel/api/deploy/exportProfiles',
        undefined,
        { silentSuccess: true },
      );
      return msg?.obj ?? [];
    },
  });

  const { data: subProfiles = [] } = useQuery({
    queryKey: ['deploy', 'subProfiles'],
    queryFn: async () => {
      const msg = await HttpUtil.get<DeploySubProfile[]>(
        '/panel/api/deploy/subProfiles',
        undefined,
        { silentSuccess: true },
      );
      return msg?.obj ?? [];
    },
  });

  const { data: nodeMetas = [] } = useQuery({
    queryKey: ['deploy', 'nodeMeta'],
    queryFn: async () => {
      const msg = await HttpUtil.get<DeployNodeMeta[]>('/panel/api/deploy/nodeMeta', undefined, {
        silentSuccess: true,
      });
      return msg?.obj ?? [];
    },
  });

  const { data: blueprints = [] } = useQuery({
    queryKey: ['deploy', 'blueprints'],
    queryFn: async () => {
      const msg = await HttpUtil.get<DeployBlueprint[]>('/panel/api/deploy/blueprints', undefined, {
        silentSuccess: true,
      });
      return msg?.obj ?? [];
    },
  });

  const { data: tokens = [] } = useQuery({
    queryKey: ['deploy', 'bootstrapTokens'],
    queryFn: async () => {
      const msg = await HttpUtil.get<DeployBootstrapToken[]>(
        '/panel/api/deploy/bootstrapTokens',
        undefined,
        { silentSuccess: true },
      );
      return msg?.obj ?? [];
    },
  });

  const refreshDeployQueries = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ['deploy'] });
    void queryClient.invalidateQueries({ queryKey: ['inbounds'] });
    void queryClient.invalidateQueries({ queryKey: ['nodes'] });
  }, [queryClient]);

  const pageClass = useMemo(() => {
    const classes = ['deploy-page'];
    if (isDark) classes.push('is-dark');
    if (isUltra) classes.push('is-ultra');
    return classes.join(' ');
  }, [isDark, isUltra]);

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      <Layout className={pageClass}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content id="content-layout" className="content-area">
            <div style={{ marginBottom: 16 }}>
              <Typography.Title level={4} style={{ margin: 0 }}>
                {t('pages.deploy.title')}
              </Typography.Title>
              <Typography.Text type="secondary">{t('pages.deploy.subtitle')}</Typography.Text>
            </div>
            <Spin aria-live="off" spinning={loadingGuides}>
              <Tabs
                defaultActiveKey="wizard"
                items={[
                  {
                    key: 'wizard',
                    label: (
                      <span>
                        <RocketOutlined aria-hidden /> {t('pages.deploy.tabs.wizard')}
                      </span>
                    ),
                    children: (
                      <ProtocolWizardTab
                        guides={guides}
                        regions={regions}
                        nodes={nodes}
                        exportProfiles={exportProfiles}
                        onDeployed={refreshDeployQueries}
                      />
                    ),
                  },
                  {
                    key: 'links',
                    label: (
                      <span>
                        <LinkOutlined aria-hidden /> {t('pages.deploy.tabs.links')}
                      </span>
                    ),
                    children: (
                      <LinkCustomizerTab
                        inbounds={inboundOptions}
                        profiles={exportProfiles}
                        onRefreshProfiles={refreshDeployQueries}
                      />
                    ),
                  },
                  {
                    key: 'sub',
                    label: (
                      <span>
                        <ShareAltOutlined aria-hidden /> {t('pages.deploy.tabs.sub')}
                      </span>
                    ),
                    children: (
                      <SubStudioTab
                        profiles={subProfiles}
                        exportProfiles={exportProfiles}
                        regions={regions}
                        onRefreshProfiles={refreshDeployQueries}
                      />
                    ),
                  },
                  {
                    key: 'fleet',
                    label: (
                      <span>
                        <ClusterOutlined aria-hidden /> {t('pages.deploy.tabs.fleet')}
                      </span>
                    ),
                    children: (
                      <FleetPortableTab
                        regions={regions}
                        nodes={nodes}
                        nodeMetas={nodeMetas}
                        blueprints={blueprints}
                        tokens={tokens}
                        onRefreshAll={refreshDeployQueries}
                      />
                    ),
                  },
                ]}
              />
            </Spin>
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
