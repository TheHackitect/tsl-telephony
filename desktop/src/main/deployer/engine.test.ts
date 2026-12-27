import fs from 'fs';
import os from 'os';
import path from 'path';
import { describe, expect, it } from 'vitest';
import {
  MANIFEST_PATH,
  VPSDeployEngine,
  detectNginxDomainConflicts,
  sanitizeDomain,
} from './engine';
import type { ExecResult, RemoteExecutor } from './types';

class MockExecutor implements RemoteExecutor {
  files = new Map<string, string>();
  portOccupied = false;
  nginxSites = '';

  async exec(command: string): Promise<ExecResult> {
    if (command.includes('/etc/os-release')) return { code: 0, stdout: 'Ubuntu 24.04 LTS\n', stderr: '' };
    if (command === 'uname -m') return { code: 0, stdout: 'x86_64\n', stderr: '' };
    if (command.includes('free -m')) return { code: 0, stdout: '4096\n', stderr: '' };
    if (command.includes('df -BG')) return { code: 0, stdout: '40\n', stderr: '' };
    if (command.includes('command -v systemctl')) return { code: 0, stdout: 'yes\n', stderr: '' };
    if (command.includes('command -v nginx')) return { code: 0, stdout: 'yes\n', stderr: '' };
    if (command.includes('command -v certbot')) return { code: 0, stdout: 'yes\n', stderr: '' };
    if (command.includes('ss -tlnH')) return { code: 0, stdout: this.portOccupied ? '0.0.0.0:8450\n' : '', stderr: '' };
    if (command.includes('api.ipify.org')) return { code: 0, stdout: '203.0.113.50\n', stderr: '' };
    if (command.includes('hostname -I')) return { code: 0, stdout: '203.0.113.50\n', stderr: '' };
    if (command.includes(`test -f ${MANIFEST_PATH}`)) return { code: 0, stdout: this.files.has(MANIFEST_PATH) ? 'yes\n' : 'no\n', stderr: '' };
    if (command.includes('test -f /etc/tsl-telephony/config.env')) return { code: 0, stdout: this.files.has('/etc/tsl-telephony/config.env') ? 'yes\n' : 'no\n', stderr: '' };
    if (command.includes('getent ahosts')) return { code: 0, stdout: '203.0.113.50\n', stderr: '' };
    if (command.includes('grep -rn "server_name"')) return { code: 0, stdout: this.nginxSites, stderr: '' };
    if (command.includes('test -f \'/etc/letsencrypt/live/')) return { code: 0, stdout: 'no\n', stderr: '' };
    if (command.includes(`cat ${MANIFEST_PATH}`)) return { code: 0, stdout: this.files.get(MANIFEST_PATH) || '', stderr: '' };
    if (command.startsWith('rm -f ') || command.startsWith('rm -rf ')) {
      const target = command.replace(/^rm -r?f\s+/, '').replace(/^'|'$/g, '');
      this.files.delete(target);
      return { code: 0, stdout: '', stderr: '' };
    }
    return { code: 0, stdout: 'active\n', stderr: '' };
  }

  async uploadFile(_localPath: string, remotePath: string): Promise<void> {
    this.files.set(remotePath, '<binary>');
  }

  async writeText(remotePath: string, content: string): Promise<void> {
    this.files.set(remotePath, content);
  }

  close() {}
}

describe('TSL Telephony VPSDeployEngine isolation & coexistence with TSL Aegis', () => {
  it('validates domains strictly and rejects injection', () => {
    expect(sanitizeDomain('SMS.TSLWeb.Site')).toBe('sms.tslweb.site');
    expect(() => sanitizeDomain('sms.tslweb.site; rm -rf /')).toThrow();
  });

  it('detects Nginx conflict with unrelated site while ignoring own tsl-telephony config', () => {
    const grepOut = [
      '/etc/nginx/sites-enabled/tsl-aegis-aegis.tslweb.site.conf: server_name aegis.tslweb.site;',
      '/etc/nginx/sites-enabled/tsl-telephony-sms.tslweb.site.conf: server_name sms.tslweb.site;',
      '/etc/nginx/sites-enabled/other.conf: server_name sms.tslweb.site;',
    ].join('\n');
    const conflicts = detectNginxDomainConflicts(grepOut, 'sms.tslweb.site');
    expect(conflicts).toHaveLength(1);
    expect(conflicts[0]).toContain('other.conf');
  });

  it('deploys isolated on port 8450 and uninstalls without touching TSL Aegis files', async () => {
    const tmpBin = fs.mkdtempSync(path.join(os.tmpdir(), 'telephony-bin-'));
    fs.writeFileSync(path.join(tmpBin, 'tsl-telephony-server-linux-amd64'), 'elf');

    const exec = new MockExecutor();
    exec.files.set('/etc/nginx/sites-enabled/tsl-aegis-aegis.tslweb.site.conf', 'aegis');
    const engine = new VPSDeployEngine(exec, tmpBin);

    const dep = await engine.deploy({
      ssh: { host: '203.0.113.50', port: 22, username: 'root' },
      port: 8450,
      domain: 'sms.tslweb.site',
      adminEmail: 'admin@tslweb.site',
      adminPassword: 'SuperStrongPassword!26',
      adminName: 'TSL Admin',
    });
    expect(dep.success).toBe(true);
    expect(dep.serverUrl).toBe('https://sms.tslweb.site');
    expect(exec.files.has('/etc/nginx/sites-available/tsl-telephony-sms.tslweb.site.conf')).toBe(true);

    const un = await engine.uninstall(false);
    expect(un.ok).toBe(true);
    expect(exec.files.has(MANIFEST_PATH)).toBe(false);
    expect(exec.files.has('/etc/nginx/sites-enabled/tsl-aegis-aegis.tslweb.site.conf')).toBe(true);
  });
});
