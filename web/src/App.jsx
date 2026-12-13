/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import React, { lazy, Suspense, useContext, useEffect, useMemo } from 'react';
import {
  Navigate,
  Route,
  Routes,
  useLocation,
  useParams,
} from 'react-router-dom';
import Loading from './components/common/ui/Loading';
import User from './pages/User';
import {
  AuthRedirect,
  PrivateRoute,
  AdminRoute,
  RootRoute,
  PermissionRoute,
  PERMISSIONS,
  isSupport,
  captureAffiliateCodeFromSearch,
} from './helpers';
import RegisterForm from './components/auth/RegisterForm';
import LoginForm from './components/auth/LoginForm';
import NotFound from './pages/NotFound';
import Forbidden from './pages/Forbidden';
import Setting from './pages/Setting';
import { StatusContext } from './context/Status';
import { parseHeaderNavModules } from './helpers/headerNav';

import PasswordResetForm from './components/auth/PasswordResetForm';
import PasswordResetConfirm from './components/auth/PasswordResetConfirm';
import Channel from './pages/Channel';
import Token from './pages/Token';
import Redemption from './pages/Redemption';
import TopUp from './pages/TopUp';
import AgentCenter from './pages/AgentCenter';
import Log from './pages/Log';
import Chat from './pages/Chat';
import Chat2Link from './pages/Chat2Link';
import Midjourney from './pages/Midjourney';
import Pricing from './pages/Pricing';
import Task from './pages/Task';
import ModelPage from './pages/Model';
import ModelDeploymentPage from './pages/ModelDeployment';
import MarketplacePermissionPage from './pages/MarketplacePermission';
import Playground from './pages/Playground';
import Subscription from './pages/Subscription';
import Agent from './pages/Agent';
import Support from './pages/Support';
import OAuth2Callback from './components/auth/OAuth2Callback';
import PersonalSetting from './components/settings/PersonalSetting';
import Setup from './pages/Setup';
import SetupCheck from './components/layout/SetupCheck';

const Home = lazy(() => import('./pages/Home'));
const Dashboard = lazy(() => import('./pages/Dashboard'));
const About = lazy(() => import('./pages/About'));
const UserAgreement = lazy(() => import('./pages/UserAgreement'));
const PrivacyPolicy = lazy(() => import('./pages/PrivacyPolicy'));
const AIConsole = lazy(() => import('./pages/AIConsole'));
const AIImage = lazy(() => import('./pages/AIImage'));
const AIVideo = lazy(() => import('./pages/AIVideo'));
const AIEcommerceTemplate = lazy(() => import('./pages/AIEcommerceTemplate'));
const AIImageLogs = lazy(() => import('./pages/AIImageLogs'));
const AIVideoLogs = lazy(() => import('./pages/AIVideoLogs'));
const Analytics = lazy(() => import('./pages/Analytics'));
const QuickLogin = lazy(() => import('./pages/QuickLogin'));
const ErrorLogs = lazy(() => import('./pages/ErrorLogs'));
const AgentErrors = lazy(() => import('./pages/AgentErrors'));
const AgentOverview = lazy(() => import('./pages/AgentOverview'));
const RiskControl = lazy(() => import('./pages/RiskControl'));

function DynamicOAuth2Callback() {
  const { provider } = useParams();
  return <OAuth2Callback type={provider} />;
}

function App() {
  const location = useLocation();
  const [statusState] = useContext(StatusContext);

  useEffect(() => {
    captureAffiliateCodeFromSearch(location.search);
  }, [location.search]);

  // 获取模型广场权限配置
  const pricingRequireAuth = useMemo(() => {
    return parseHeaderNavModules(statusState?.status?.HeaderNavModules).pricing
      .requireAuth;
  }, [statusState?.status?.HeaderNavModules]);

  return (
    <SetupCheck>
      <Routes>
        <Route
          path='/'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <Home />
            </Suspense>
          }
        />
        <Route
          path='/setup'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <Setup />
            </Suspense>
          }
        />
        <Route path='/forbidden' element={<Forbidden />} />
        <Route
          path='/console/models'
          element={
            <AdminRoute>
              <ModelPage />
            </AdminRoute>
          }
        />
        <Route
          path='/console/deployment'
          element={
            <AdminRoute>
              <ModelDeploymentPage />
            </AdminRoute>
          }
        />
        <Route
          path='/console/marketplace-permission'
          element={
            <AdminRoute>
              <MarketplacePermissionPage />
            </AdminRoute>
          }
        />
        <Route
          path='/console/subscription'
          element={
            <AdminRoute>
              <Subscription />
            </AdminRoute>
          }
        />
        <Route
          path='/console/channel'
          element={
            <AdminRoute>
              <Channel />
            </AdminRoute>
          }
        />
        <Route
          path='/console/analytics'
          element={
            <AdminRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Analytics />
              </Suspense>
            </AdminRoute>
          }
        />
        <Route
          path='/console/agent'
          element={
            <PermissionRoute permission={PERMISSIONS.AGENT_DOWNLINE_ASSIGN}>
              <Agent />
            </PermissionRoute>
          }
        />
        <Route
          path='/console/token'
          element={
            <PrivateRoute>
              <Token />
            </PrivateRoute>
          }
        />
        <Route
          path='/quick-login'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>}>
                <QuickLogin />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/ai'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AIConsole />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/ai-image'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AIImage />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/ai-video'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AIVideo />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/ai-ecommerce-template'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AIEcommerceTemplate />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/ai-image-logs'
          element={
            <AdminRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AIImageLogs />
              </Suspense>
            </AdminRoute>
          }
        />
        <Route
          path='/console/ai-video-logs'
          element={
            <AdminRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AIVideoLogs />
              </Suspense>
            </AdminRoute>
          }
        />
        <Route
          path='/console/playground'
          element={
            <PrivateRoute>
              <Playground />
            </PrivateRoute>
          }
        />
        <Route
          path='/console/redemption'
          element={
            <PermissionRoute permission={PERMISSIONS.REDEMPTION_READ}>
              <Redemption />
            </PermissionRoute>
          }
        />
        <Route
          path='/console/user'
          element={
            <PermissionRoute permission={PERMISSIONS.USER_QUOTA_DECREASE}>
              <User />
            </PermissionRoute>
          }
        />
        <Route
          path='/console/support'
          element={
            <PermissionRoute permission={PERMISSIONS.SUPPORT_REPLY}>
              <Support />
            </PermissionRoute>
          }
        />
        <Route
          path='/console/error-logs'
          element={
            <PermissionRoute permission={PERMISSIONS.ERROR_LOG_READ}>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <ErrorLogs />
              </Suspense>
            </PermissionRoute>
          }
        />
        <Route
          path='/console/risk-control'
          element={
            <RootRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <RiskControl />
              </Suspense>
            </RootRoute>
          }
        />
        <Route
          path='/user/reset'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <PasswordResetConfirm />
            </Suspense>
          }
        />
        <Route
          path='/login'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <AuthRedirect>
                <LoginForm />
              </AuthRedirect>
            </Suspense>
          }
        />
        <Route
          path='/register'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <AuthRedirect>
                <RegisterForm />
              </AuthRedirect>
            </Suspense>
          }
        />
        <Route
          path='/reset'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <PasswordResetForm />
            </Suspense>
          }
        />
        <Route
          path='/oauth/github'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <OAuth2Callback type='github'></OAuth2Callback>
            </Suspense>
          }
        />
        <Route
          path='/oauth/discord'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <OAuth2Callback type='discord'></OAuth2Callback>
            </Suspense>
          }
        />
        <Route
          path='/oauth/oidc'
          element={
            <Suspense fallback={<Loading></Loading>}>
              <OAuth2Callback type='oidc'></OAuth2Callback>
            </Suspense>
          }
        />
        <Route
          path='/oauth/linuxdo'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <OAuth2Callback type='linuxdo'></OAuth2Callback>
            </Suspense>
          }
        />
        <Route
          path='/oauth/:provider'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <DynamicOAuth2Callback />
            </Suspense>
          }
        />
        <Route
          path='/console/setting'
          element={
            <AdminRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Setting />
              </Suspense>
            </AdminRoute>
          }
        />
        <Route
          path='/console/personal'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <PersonalSetting />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/topup'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <TopUp />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/agent-center'
          element={
            <PrivateRoute>
              <AgentCenter />
            </PrivateRoute>
          }
        />
        <Route
          path='/console/agent-errors'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AgentErrors />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/agent-overview'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <AgentOverview />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/log'
          element={
            <PrivateRoute>
              <Log />
            </PrivateRoute>
          }
        />
        <Route
          path='/console'
          element={
            isSupport() ? (
              <Navigate to='/console/user' replace />
            ) : (
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Dashboard />
                </Suspense>
              </PrivateRoute>
            )
          }
        />
        <Route
          path='/console/midjourney'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Midjourney />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/console/task'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Task />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route
          path='/pricing'
          element={
            pricingRequireAuth ? (
              <PrivateRoute>
                <Suspense
                  fallback={<Loading></Loading>}
                  key={location.pathname}
                >
                  <Pricing />
                </Suspense>
              </PrivateRoute>
            ) : (
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Pricing />
              </Suspense>
            )
          }
        />
        <Route
          path='/about'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <About />
            </Suspense>
          }
        />
        <Route
          path='/user-agreement'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <UserAgreement />
            </Suspense>
          }
        />
        <Route
          path='/privacy-policy'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <PrivacyPolicy />
            </Suspense>
          }
        />
        <Route
          path='/console/chat/:id?'
          element={
            <Suspense fallback={<Loading></Loading>} key={location.pathname}>
              <Chat />
            </Suspense>
          }
        />
        {/* 方便使用chat2link直接跳转聊天... */}
        <Route
          path='/chat2link'
          element={
            <PrivateRoute>
              <Suspense fallback={<Loading></Loading>} key={location.pathname}>
                <Chat2Link />
              </Suspense>
            </PrivateRoute>
          }
        />
        <Route path='*' element={<NotFound />} />
      </Routes>
    </SetupCheck>
  );
}

export default App;
