import { contextBridge, ipcRenderer } from 'electron';
import type { DeployOptions, SSHConnectionConfig } from './deployer/types';

contextBridge.exposeInMainWorld('telephonyDesktop', {
  isDesktop: true,
  platform: process.platform,
  version: '1.0.0',
  preflightCheck: (ssh: SSHConnectionConfig, port: number, domain?: string) =>
    ipcRenderer.invoke('telephony:preflight', ssh, port, domain),
  deployServer: (opts: DeployOptions) =>
    ipcRenderer.invoke('telephony:deploy', opts),
  serverAction: (ssh: SSHConnectionConfig, action: string) =>
    ipcRenderer.invoke('telephony:server-action', ssh, action),
  updateDomain: (ssh: SSHConnectionConfig, domain: string, certEmail: string, port: number) =>
    ipcRenderer.invoke('telephony:update-domain', ssh, domain, certEmail, port),
  previewUninstall: (ssh: SSHConnectionConfig) =>
    ipcRenderer.invoke('telephony:preview-uninstall', ssh),
  uninstallServer: (ssh: SSHConnectionConfig, deleteData: boolean) =>
    ipcRenderer.invoke('telephony:uninstall', ssh, deleteData),
  onDeployLog: (cb: (line: string) => void) => {
    const listener = (_ev: Electron.IpcRendererEvent, line: string) => cb(line);
    ipcRenderer.on('telephony:deploy-log', listener);
    return () => ipcRenderer.removeListener('telephony:deploy-log', listener);
  },
});
