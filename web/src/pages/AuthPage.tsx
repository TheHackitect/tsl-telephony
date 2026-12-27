import React, { useEffect, useState } from 'react';
import { Radio, ShieldCheck, Server, KeyRound, Mail, ArrowLeft, Rocket, CheckCircle2 } from 'lucide-react';
import { apiFetch, getServerBaseUrl, saveTokens, setServerBaseUrl } from '../api/client';
import { PasswordInput } from '../components/PasswordInput';
import type { User } from '../types/telephony';

interface AuthPageProps {
  onAuthenticated: (user: User) => void;
  onOpenDeployer?: () => void;
}

export const AuthPage: React.FC<AuthPageProps> = ({ onAuthenticated, onOpenDeployer }) => {
  const [serverUrl, setUrl] = useState(getServerBaseUrl());
  const [initialized, setInitialized] = useState<boolean | null>(null);
  const [smtpConfigured, setSmtpConfigured] = useState(false);
  const [mode, setMode] = useState<'login' | 'setup' | 'mfa' | 'forgot' | 'reset'>('login');

  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [otpCode, setOtpCode] = useState('');

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const checkServer = async (targetUrl?: string) => {
    setError('');
    if (targetUrl) setServerBaseUrl(targetUrl);
    try {
      const st = await apiFetch<{ initialized: boolean; smtp_configured: boolean }>('/api/v1/auth/setup-status', { skipAuth: true });
      setInitialized(st.initialized);
      setSmtpConfigured(st.smtp_configured);
      setMode(st.initialized ? 'login' : 'setup');
    } catch (e: any) {
      setInitialized(null);
      setError(`Cannot reach TSL Telephony Server at ${getServerBaseUrl()}: ${e.message}`);
    }
  };

  useEffect(() => {
    checkServer();
  }, []);

  const handleSetup = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (password.length < 8) return setError('Password must be at least 8 characters.');
    if (password !== confirmPassword) return setError('Passwords do not match.');
    setLoading(true);
    try {
      const res = await apiFetch('/api/v1/auth/setup', {
        method: 'POST',
        skipAuth: true,
        body: JSON.stringify({ email, name, password }),
      });
      saveTokens(res.access_token, res.refresh_token);
      onAuthenticated(res.user);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setLoading(true);
    try {
      const res = await apiFetch('/api/v1/auth/login', {
        method: 'POST',
        skipAuth: true,
        body: JSON.stringify({ email, password }),
      });
      if (res.mfa_required) {
        setNotice(res.message || '6-digit verification code sent to your email.');
        setMode('mfa');
      } else {
        saveTokens(res.access_token, res.refresh_token);
        onAuthenticated(res.user);
      }
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleVerifyMFA = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const res = await apiFetch('/api/v1/auth/verify-otp', {
        method: 'POST',
        skipAuth: true,
        body: JSON.stringify({ email, code: otpCode }),
      });
      saveTokens(res.access_token, res.refresh_token);
      onAuthenticated(res.user);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleForgot = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const res = await apiFetch('/api/v1/auth/password-reset/request', {
        method: 'POST',
        skipAuth: true,
        body: JSON.stringify({ email }),
      });
      setNotice(res.message || 'Recovery code sent via SMTP.');
      setMode('reset');
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleResetConfirm = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (password.length < 8) return setError('New password must be at least 8 characters.');
    if (password !== confirmPassword) return setError('Passwords do not match.');
    setLoading(true);
    try {
      await apiFetch('/api/v1/auth/password-reset/confirm', {
        method: 'POST',
        skipAuth: true,
        body: JSON.stringify({ email, code: otpCode, new_password: password }),
      });
      setNotice('Password updated successfully. Sign in with your new password.');
      setPassword('');
      setConfirmPassword('');
      setOtpCode('');
      setMode('login');
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const inputCls = 'w-full bg-slate-950/90 border border-slate-700/80 focus:border-cyan-400 focus:outline-none rounded-xl px-3.5 py-2.5 text-sm text-slate-100 placeholder:text-slate-500';

  return (
    <div className="min-h-screen bg-[#050914] text-slate-100 flex items-center justify-center p-4 relative overflow-hidden">
      <div className="pointer-events-none absolute -top-32 -left-32 w-96 h-96 bg-cyan-500/10 rounded-full blur-3xl" />
      <div className="pointer-events-none absolute -bottom-32 -right-32 w-96 h-96 bg-emerald-500/10 rounded-full blur-3xl" />

      <div className="w-full max-w-md space-y-5 relative z-10">
        <div className="text-center space-y-2">
          <div className="inline-flex items-center justify-center w-14 h-14 rounded-2xl bg-gradient-to-br from-cyan-500 to-emerald-500 shadow-lg shadow-cyan-500/20">
            <Radio className="w-7 h-7 text-slate-950" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight">TSL Telephony</h1>
          <p className="text-xs text-slate-400">
            Multi-Phone Multi-SIM SMS Gateway, OTP & Conversation API • Thehackitect Solutions Limited
          </p>
        </div>

        {/* Server URL Picker */}
        <div className="p-3.5 rounded-2xl bg-slate-900/80 border border-slate-800 space-y-2">
          <div className="flex items-center justify-between text-[11px] text-slate-400">
            <span className="flex items-center gap-1.5 font-medium"><Server className="w-3.5 h-3.5 text-cyan-400" /> Telephony Server Endpoint</span>
            <span className={initialized !== null ? 'text-emerald-400' : 'text-amber-400'}>
              {initialized !== null ? 'Connected' : 'Unreachable'}
            </span>
          </div>
          <div className="flex gap-2">
            <input
              value={serverUrl}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://sms.yourdomain.com or http://VPS:8450"
              className="flex-1 bg-slate-950 border border-slate-700 rounded-lg px-3 py-1.5 text-xs font-mono text-slate-200"
            />
            <button
              type="button"
              onClick={() => checkServer(serverUrl)}
              className="px-3 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs font-medium"
            >
              Connect
            </button>
          </div>
        </div>

        {/* Auth Card */}
        <div className="p-6 rounded-2xl bg-slate-900/90 border border-slate-800 shadow-2xl space-y-4">
          {error && (
            <div className="p-3 rounded-xl bg-red-500/10 border border-red-500/30 text-xs text-red-300">{error}</div>
          )}
          {notice && (
            <div className="p-3 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-xs text-emerald-300 flex items-center gap-2">
              <CheckCircle2 className="w-4 h-4 shrink-0" /> {notice}
            </div>
          )}

          {mode === 'setup' && (
            <form onSubmit={handleSetup} className="space-y-3.5">
              <div>
                <h2 className="text-base font-bold flex items-center gap-2"><ShieldCheck className="w-4 h-4 text-emerald-400" /> Initialize Super Administrator</h2>
                <p className="text-xs text-slate-400 mt-0.5">First-time setup creates your master account plus default OTP and Marketing gateway pools.</p>
              </div>
              <input value={name} onChange={(e) => setName(e.target.value)} placeholder="Administrator Name" required className={inputCls} />
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="Admin Email (e.g. admin@tslweb.site)" required className={inputCls} />
              <PasswordInput value={password} onChange={(e) => setPassword(e.target.value)} placeholder="Master Password (8+ chars)" required showStrength className={inputCls} />
              <PasswordInput value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)} placeholder="Confirm Password" required className={inputCls} />
              <button disabled={loading} className="w-full py-2.5 rounded-xl bg-gradient-to-r from-cyan-500 to-emerald-500 text-slate-950 font-bold text-sm hover:opacity-95 disabled:opacity-50">
                {loading ? 'Initializing...' : 'Initialize TSL Telephony'}
              </button>
            </form>
          )}

          {mode === 'login' && (
            <form onSubmit={handleLogin} className="space-y-3.5">
              <div>
                <h2 className="text-base font-bold flex items-center gap-2"><KeyRound className="w-4 h-4 text-cyan-400" /> Sign In</h2>
                <p className="text-xs text-slate-400 mt-0.5">Access your phone gateway pools, API keys, and live SMS inbox.</p>
              </div>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="Administrator Email" required className={inputCls} />
              <PasswordInput value={password} onChange={(e) => setPassword(e.target.value)} placeholder="Password" required className={inputCls} />
              <div className="flex items-center justify-between text-xs">
                <button type="button" onClick={() => { setError(''); setNotice(''); setMode('forgot'); }} className="text-cyan-400 hover:underline">
                  Forgot password?
                </button>
                {smtpConfigured && <span className="text-[11px] text-emerald-400">SMTP Recovery Active</span>}
              </div>
              <button disabled={loading} className="w-full py-2.5 rounded-xl bg-gradient-to-r from-cyan-500 to-emerald-500 text-slate-950 font-bold text-sm hover:opacity-95 disabled:opacity-50">
                {loading ? 'Authenticating...' : 'Sign In'}
              </button>
            </form>
          )}

          {mode === 'mfa' && (
            <form onSubmit={handleVerifyMFA} className="space-y-3.5">
              <h2 className="text-base font-bold flex items-center gap-2"><Mail className="w-4 h-4 text-cyan-400" /> Two-Factor Email OTP</h2>
              <p className="text-xs text-slate-400">Enter the 6-digit verification code sent to <b>{email}</b>.</p>
              <input value={otpCode} onChange={(e) => setOtpCode(e.target.value)} placeholder="6-Digit Code" maxLength={8} required className={`${inputCls} text-center tracking-[0.35em] font-mono text-lg`} />
              <button disabled={loading} className="w-full py-2.5 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">
                {loading ? 'Verifying...' : 'Verify & Sign In'}
              </button>
              <button type="button" onClick={() => setMode('login')} className="w-full text-xs text-slate-400 hover:text-white flex items-center justify-center gap-1">
                <ArrowLeft className="w-3.5 h-3.5" /> Back to Login
              </button>
            </form>
          )}

          {mode === 'forgot' && (
            <form onSubmit={handleForgot} className="space-y-3.5">
              <h2 className="text-base font-bold">Recover Password via SMTP</h2>
              <p className="text-xs text-slate-400">We will send a 6-digit one-time recovery code to your registered email address.</p>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="Registered Admin Email" required className={inputCls} />
              <button disabled={loading} className="w-full py-2.5 rounded-xl bg-cyan-500 text-slate-950 font-bold text-sm">
                {loading ? 'Sending...' : 'Send Recovery Code'}
              </button>
              <button type="button" onClick={() => setMode('login')} className="w-full text-xs text-slate-400 hover:text-white flex items-center justify-center gap-1">
                <ArrowLeft className="w-3.5 h-3.5" /> Back to Login
              </button>
            </form>
          )}

          {mode === 'reset' && (
            <form onSubmit={handleResetConfirm} className="space-y-3.5">
              <h2 className="text-base font-bold">Set New Password</h2>
              <input value={otpCode} onChange={(e) => setOtpCode(e.target.value)} placeholder="6-Digit Email Recovery Code" required className={`${inputCls} font-mono tracking-widest`} />
              <PasswordInput value={password} onChange={(e) => setPassword(e.target.value)} placeholder="New Password (8+ chars)" required showStrength className={inputCls} />
              <PasswordInput value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)} placeholder="Confirm New Password" required className={inputCls} />
              <button disabled={loading} className="w-full py-2.5 rounded-xl bg-emerald-500 text-slate-950 font-bold text-sm">
                {loading ? 'Updating...' : 'Reset Password'}
              </button>
              <button type="button" onClick={() => setMode('login')} className="w-full text-xs text-slate-400 hover:text-white flex items-center justify-center gap-1">
                <ArrowLeft className="w-3.5 h-3.5" /> Back to Login
              </button>
            </form>
          )}

          {window.telephonyDesktop && onOpenDeployer && (
            <div className="pt-3 border-t border-slate-800">
              <button
                type="button"
                onClick={onOpenDeployer}
                className="w-full flex items-center justify-center gap-2 py-2.5 rounded-xl bg-slate-800 hover:bg-slate-700 text-cyan-300 text-xs font-semibold"
              >
                <Rocket className="w-4 h-4" /> Don't have a server yet? Deploy to Linux VPS via SSH
              </button>
            </div>
          )}
        </div>

        <p className="text-center text-[11px] text-slate-500">
          Powered by <a href="https://tslweb.site" target="_blank" rel="noreferrer" className="text-cyan-400 hover:underline">Thehackitect Solutions Limited</a>
        </p>
      </div>
    </div>
  );
};
