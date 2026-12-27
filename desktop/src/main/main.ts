import { app, BrowserWindow, ipcMain } from 'electron';
import path from 'path';
import { SSHRemoteExecutor } from './deployer/executor';
import { VPSDeployEngine, sanitizeDomain } from './deployer/engine';
import type { DeployOptions, SSHConnectionConfig } from './deployer/types';

let mainWindow: BrowserWindow | null = null;

function resolveServerBinDir(): string {
  return app.isPackaged
    ? path.join(process.resourcesPath, 'server-bin')
    : path.join(__dirname, '..', '..', 'resources', 'server-bin');
}

function resolveWebIndex(): string {
  return app.isPackaged
    ? path.join(process.resourcesPath, 'web-dist', 'index.html')
    : path.join(__dirname, '..', '..', '..', 'web', 'dist', 'index.html');
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1360,
    height: 860,
    minWidth: 1024,
    minHeight: 680,
    title: 'TSL Telephony Desktop — Thehackitect Solutions Limited',
    backgroundColor: '#050914',
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });
  mainWindow.setMenuBarVisibility(false);
  const devUrl = process.env.TELEPHONY_DEV_URL;
  if (devUrl) mainWindow.loadURL(devUrl);
  else mainWindow.loadFile(resolveWebIndex());
}

async function withSSH<T>(cfg: SSHConnectionConfig, fn: (engine: VPSDeployEngine) => Promise<T>): Promise<T> {
  const exec = await SSHRemoteExecutor.connect(cfg);
  try {
    const engine = new VPSDeployEngine(exec, resolveServerBinDir(), (line) => {
      mainWindow?.webContents.send('telephony:deploy-log', line);
    });
    return await fn(engine);
  } finally {
    exec.close();
  }
}

ipcMain.handle('telephony:preflight', (_ev, ssh: SSHConnectionConfig, port: number, domain?: string) =>
  withSSH(ssh, (engine) => engine.runPreflight(port, domain)),
);

ipcMain.handle('telephony:deploy', (_ev, opts: DeployOptions) =>
  withSSH(opts.ssh, (engine) => engine.deploy(opts)),
);

ipcMain.handle('telephony:server-action', (_ev, ssh: SSHConnectionConfig, action: 'status' | 'start' | 'stop' | 'restart' | 'logs' | 'diagnose' | 'backup') =>
  withSSH(ssh, (engine) => engine.serverAction(action)),
);

ipcMain.handle('telephony:update-domain', (_ev, ssh: SSHConnectionConfig, domain: string, certEmail: string, port: number) =>
  withSSH(ssh, async (engine) => {
    const logs: string[] = [];
    const emit = (m: string) => { logs.push(m); mainWindow?.webContents.send('telephony:deploy-log', m); };
    const pre = await engine.runPreflight(port, domain);
    if (pre.domainCheck?.nginxConflict) {
      return { success: false, serverUrl: '', resourcesCreated: [], logs, error: pre.errors.join(' | ') };
    }
    const clean = sanitizeDomain(domain);
    const res = await engine.configureIsolatedDomain(clean, certEmail, port, pre.hasCertbot, emit);
    await engine.updateManifestDomain(clean, res.available, res.enabled);
    return { success: true, serverUrl: res.url, resourcesCreated: [res.available, res.enabled], logs };
  }),
);

ipcMain.handle('telephony:preview-uninstall', (_ev, ssh: SSHConnectionConfig) =>
  withSSH(ssh, (engine) => engine.previewUninstall()),
);

ipcMain.handle('telephony:uninstall', (_ev, ssh: SSHConnectionConfig, deleteData: boolean) =>
  withSSH(ssh, (engine) => engine.uninstall(deleteData)),
);

app.whenReady().then(() => {
  createWindow();
  app.on('activate', () => {
    if (BrowserWindow.getAllWindows().length === 0) createWindow();
  });
});

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') app.quit();
});
