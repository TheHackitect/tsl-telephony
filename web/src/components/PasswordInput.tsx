import React, { useState } from 'react';
import { Eye, EyeOff } from 'lucide-react';

interface PasswordInputProps extends Omit<React.InputHTMLAttributes<HTMLInputElement>, 'type'> {
  showStrength?: boolean;
}

export function getPasswordStrength(pw: string): { score: number; label: string; color: string } {
  if (!pw) return { score: 0, label: '', color: 'bg-slate-700' };
  let score = 0;
  if (pw.length >= 8) score++;
  if (pw.length >= 12) score++;
  if (/[A-Z]/.test(pw) && /[a-z]/.test(pw)) score++;
  if (/\d/.test(pw) && /[^A-Za-z0-9]/.test(pw)) score++;
  if (score <= 1) return { score: 1, label: 'Weak', color: 'bg-red-500' };
  if (score === 2) return { score: 2, label: 'Fair', color: 'bg-amber-500' };
  if (score === 3) return { score: 3, label: 'Strong', color: 'bg-sky-500' };
  return { score: 4, label: 'Very Strong', color: 'bg-emerald-500' };
}

export const PasswordInput: React.FC<PasswordInputProps> = ({
  showStrength = false,
  className = '',
  value,
  ...rest
}) => {
  const [visible, setVisible] = useState(false);
  const str = typeof value === 'string' ? value : '';
  const strength = showStrength ? getPasswordStrength(str) : null;

  return (
    <div className="space-y-1.5">
      <div className="relative">
        <input
          {...rest}
          value={value}
          type={visible ? 'text' : 'password'}
          className={`pr-10 ${className}`}
        />
        <button
          type="button"
          tabIndex={-1}
          onClick={() => setVisible((v) => !v)}
          aria-label={visible ? 'Hide password' : 'Show password'}
          title={visible ? 'Hide password' : 'Show password'}
          className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-slate-400 hover:text-cyan-400 transition-colors"
        >
          {visible ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
        </button>
      </div>
      {strength && str.length > 0 && (
        <div className="flex items-center gap-2">
          <div className="flex-1 flex gap-1 h-1">
            {[1, 2, 3, 4].map((n) => (
              <div
                key={n}
                className={`flex-1 rounded-full transition-colors ${n <= strength.score ? strength.color : 'bg-slate-800'}`}
              />
            ))}
          </div>
          <span className="text-[10px] font-medium text-slate-400">{strength.label}</span>
        </div>
      )}
    </div>
  );
};
