import { useState, useEffect } from 'react';
import { getApiBase, setApiBase, getStoredUser, setToken, setStoredUser } from './api/client';
import { CommandCenter } from './views/CommandCenter';
import { OpsConsole } from './views/OpsConsole';
import { LiveMonitor } from './views/LiveMonitor';

const TABS = [
  { key: 'command', label: 'Command Center' },
  { key: 'ops', label: 'Ops Console' },
  { key: 'monitor', label: 'Live Monitor' },
];

function App() {
  const [tab, setTab] = useState(() => {
    try {
      return localStorage.getItem('gec_tab') || 'command';
    } catch {
      return 'command';
    }
  });
  const [token, setTokenState] = useState(() => {
    try {
      return localStorage.getItem('gec_token') || '';
    } catch {
      return '';
    }
  });
  const [user, setUserState] = useState(() => getStoredUser());
  const [workspaceID, setWorkspaceID] = useState(() => {
    try {
      return localStorage.getItem('gec_workspace') || null;
    } catch {
      return null;
    }
  });

  useEffect(() => {
    try {
      localStorage.setItem('gec_tab', tab);
    } catch {}
  }, [tab]);

  useEffect(() => {
    try {
      if (workspaceID) localStorage.setItem('gec_workspace', workspaceID);
      else localStorage.removeItem('gec_workspace');
    } catch {}
  }, [workspaceID]);

  const handleAuthChange = (t, u) => {
    setTokenState(t || '');
    setUserState(u || null);
  };

  const handleWorkspaceChange = (id) => {
    setWorkspaceID(id);
  };

  return (
    <div className="app-shell">
      <header className="app-header">
        <div className="app-brand">
          <div className="app-logo">GEC</div>
          <div className="app-title">
            <h1>Genie EdgeCloud</h1>
            <span className="app-subtitle">Task Platform</span>
          </div>
        </div>
        <nav className="app-tabs" role="tablist">
          {TABS.map((t) => (
            <button
              key={t.key}
              role="tab"
              aria-selected={tab === t.key}
              className={`app-tab ${tab === t.key ? 'active' : ''}`}
              onClick={() => setTab(t.key)}
            >
              {t.label}
            </button>
          ))}
        </nav>
        <div className="app-meta">
          {user ? (
            <span className="app-user">{user.username}</span>
          ) : (
            <span className="app-user">Guest</span>
          )}
        </div>
      </header>

      <main className="app-main">
        {tab === 'command' && (
          <CommandCenter workspaceID={workspaceID} />
        )}
        {tab === 'ops' && (
          <OpsConsole
            token={token}
            user={user}
            onAuthChange={handleAuthChange}
            workspaceID={workspaceID}
            onWorkspaceChange={handleWorkspaceChange}
          />
        )}
        {tab === 'monitor' && (
          <LiveMonitor workspaceID={workspaceID} />
        )}
      </main>

      <footer className="app-footer">
        <span className="hint">API: {getApiBase() || window.location.origin}</span>
        <span className="hint">{workspaceID ? `Workspace: ${workspaceID}` : 'All workspaces'}</span>
      </footer>
    </div>
  );
}

export default App;
