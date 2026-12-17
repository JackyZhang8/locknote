import { useEffect, useRef, useState } from 'react';
import { Lock, Eye, EyeOff, Key, AlertCircle, Check, RefreshCw } from 'lucide-react';
import { useStore } from '../store';
import { useI18n } from '../i18n';
import { translateAppError } from '../appError';
import { isValidRecoveryKey, normalizeRecoveryKey } from '../recoveryKey';
import * as App from '../../wailsjs/go/main/App';

type Step = 'password' | 'recovery' | 'verify';

export function SetupScreen() {
  const { setFirstRun, setUnlocked } = useStore();
  const { t, language, setLanguage } = useI18n();
  const [step, setStep] = useState<Step>('password');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [hint, setHint] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [dataKey, setDataKey] = useState('');
  const [verifyKey, setVerifyKey] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const pending = useRef(false);
  const stepInput = useRef<HTMLInputElement>(null);
  const confirmInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    stepInput.current?.focus();
  }, [step]);

  const runPending = async (action: () => Promise<void>) => {
    if (pending.current) return;

    pending.current = true;
    setLoading(true);
    setError('');
    try {
      await action();
    } catch (err) {
      const detail = translateAppError(err, t, t.auth.setupFailed);
      setError(detail === t.auth.setupFailed ? detail : `${t.auth.setupFailed}：${detail}`);
      stepInput.current?.focus();
    } finally {
      pending.current = false;
      setLoading(false);
    }
  };

  const generateDataKey = (advanceToRecovery: boolean) => runPending(async () => {
    const key = await App.GenerateDataKey();
    setDataKey(key);
    if (advanceToRecovery) {
      setStep('recovery');
    } else {
      stepInput.current?.focus();
    }
  });

  const handleSetPassword = () => {
    if (pending.current) return;

    if (password.length < 6) {
      setError(t.settings.passwordMinLength);
      stepInput.current?.focus();
      return;
    }

    if (password !== confirmPassword) {
      setError(t.settings.passwordMismatch);
      confirmInput.current?.focus();
      return;
    }

    void generateDataKey(true);
  };

  const handleConfirmDataKey = () => {
    if (pending.current) return;

    if (!isValidRecoveryKey(dataKey)) {
      setError(t.auth.dataKeyLengthError);
      stepInput.current?.focus();
      return;
    }

    setDataKey(normalizeRecoveryKey(dataKey));
    setVerifyKey('');
    setError('');
    setStep('verify');
  };

  const handleVerifyDataKey = () => {
    if (pending.current) return;

    if (!isValidRecoveryKey(verifyKey)) {
      setError(t.auth.dataKeyLengthError);
      stepInput.current?.focus();
      return;
    }

    if (normalizeRecoveryKey(verifyKey) !== dataKey) {
      setError(t.auth.dataKeyMismatch);
      stepInput.current?.focus();
      return;
    }

    void runPending(async () => {
      const result = await App.SetupPassword(password, hint, dataKey);
      if (result) {
        setFirstRun(false);
        setUnlocked(true);
      } else {
        setError(t.auth.setupFailed);
        stepInput.current?.focus();
      }
    });
  };

  const goBack = (previousStep: Step) => {
    if (pending.current) return;
    setError('');
    setVerifyKey('');
    setStep(previousStep);
  };

  const keyGroups = step === 'recovery' && isValidRecoveryKey(dataKey)
    ? normalizeRecoveryKey(dataKey).match(/.{4}/g)
    : null;
  const keyInvalid = error === t.auth.dataKeyLengthError || error === t.auth.dataKeyMismatch;

  return (
    <div className="h-screen overflow-y-auto flex flex-col bg-background px-4 py-6">
      <div className="my-auto self-center shrink-0 w-full max-w-md">
        {step === 'password' && (
          <div className="mb-3 flex justify-end">
            <div className="inline-flex flex-wrap items-center justify-end gap-1 p-1 rounded-xl border border-gray-200 bg-white shadow-sm">
              <button
                type="button"
                onClick={() => { setError(''); setLanguage('zh-CN'); }}
                disabled={loading}
                aria-pressed={language === 'zh-CN'}
                className={`px-3 py-1.5 text-sm rounded-full transition-colors ${
                  language === 'zh-CN'
                    ? 'bg-accent text-white'
                    : 'text-gray-600 hover:bg-gray-50'
                }`}
              >
                {t.settings.languageChinese}
              </button>
              <button
                type="button"
                onClick={() => { setError(''); setLanguage('zh-TW'); }}
                disabled={loading}
                aria-pressed={language === 'zh-TW'}
                className={`px-3 py-1.5 text-sm rounded-full transition-colors ${
                  language === 'zh-TW'
                    ? 'bg-accent text-white'
                    : 'text-gray-600 hover:bg-gray-50'
                }`}
              >
                {t.settings.languageTraditionalChinese}
              </button>
              <button
                type="button"
                onClick={() => { setError(''); setLanguage('en-US'); }}
                disabled={loading}
                aria-pressed={language === 'en-US'}
                className={`px-3 py-1.5 text-sm rounded-full transition-colors ${
                  language === 'en-US'
                    ? 'bg-accent text-white'
                    : 'text-gray-600 hover:bg-gray-50'
                }`}
              >
                {t.settings.languageEnglish}
              </button>
            </div>
          </div>
        )}

        <div className="w-full p-5 sm:p-8 bg-white rounded-2xl shadow-lg border border-primary-100">
        <div className="flex justify-center mb-6">
          <div className="w-16 h-16 bg-primary-100 rounded-full flex items-center justify-center">
            <Lock className="w-8 h-8 text-accent" />
          </div>
        </div>

        <h1 className={`text-2xl font-bold text-center text-gray-800 ${step === 'password' ? 'mb-2' : 'mb-6'}`}>{t.auth.welcome}</h1>
        {step === 'password' && (
          <p className="text-center text-gray-500 mb-6">{t.auth.setupPasswordDesc}</p>
        )}

        {step === 'password' && (
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              handleSetPassword();
            }}
          >
            <div>
              <label htmlFor="setup-password" className="block text-sm font-medium text-gray-700 mb-1">{t.auth.setupPassword}</label>
              <div className="relative">
                <input
                  id="setup-password"
                  ref={stepInput}
                  type={showPassword ? 'text' : 'password'}
                  autoComplete="new-password"
                  readOnly={loading}
                  value={password}
                  aria-invalid={error === t.settings.passwordMinLength}
                  aria-describedby={error === t.settings.passwordMinLength ? 'setup-error' : undefined}
                  onChange={(e) => {
                    setPassword(e.target.value);
                    setError('');
                  }}
                  className="w-full pl-4 pr-11 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent"
                  placeholder={t.auth.passwordPlaceholderMin}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  aria-label={t.auth.password}
                  aria-pressed={showPassword}
                  aria-controls="setup-password setup-confirm-password"
                  disabled={loading}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600"
                >
                  {showPassword ? <EyeOff className="w-5 h-5" /> : <Eye className="w-5 h-5" />}
                </button>
              </div>
            </div>

            <div>
              <label htmlFor="setup-confirm-password" className="block text-sm font-medium text-gray-700 mb-1">{t.settings.confirmPassword}</label>
              <input
                id="setup-confirm-password"
                ref={confirmInput}
                type={showPassword ? 'text' : 'password'}
                autoComplete="new-password"
                readOnly={loading}
                value={confirmPassword}
                aria-invalid={error === t.settings.passwordMismatch}
                aria-describedby={error === t.settings.passwordMismatch ? 'setup-error' : undefined}
                onChange={(e) => {
                  setConfirmPassword(e.target.value);
                  setError('');
                }}
                className="w-full px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent"
                placeholder={t.auth.confirmPasswordPlaceholder}
              />
            </div>

            <div>
              <label htmlFor="setup-hint" className="block text-sm font-medium text-gray-700 mb-1">{t.auth.passwordHint}</label>
              <input
                id="setup-hint"
                type="text"
                readOnly={loading}
                value={hint}
                onChange={(e) => setHint(e.target.value)}
                className="w-full px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent"
                placeholder={t.auth.passwordHintPlaceholder}
              />
            </div>

            {error && (
              <div id="setup-error" role="alert" className="flex items-center gap-2 text-red-500 text-sm">
                <AlertCircle aria-hidden="true" className="w-4 h-4 shrink-0" />
                {error}
              </div>
            )}

            <button
              type="submit"
              disabled={loading || !password || !confirmPassword}
              className="flow-primary w-full"
            >
              {loading ? t.common.loading : t.common.next}
            </button>
          </form>
        )}

        {step === 'recovery' && (
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              handleConfirmDataKey();
            }}
          >
            <div className="bg-yellow-50 border border-yellow-200 rounded-lg p-4">
              <div className="flex items-start gap-3">
                <Key aria-hidden="true" className="w-5 h-5 shrink-0 text-yellow-600 mt-0.5" />
                <div>
                  <h2 className="font-medium text-yellow-800">{t.auth.dataKeyTitle}</h2>
                  <p id="setup-recovery-desc" className="text-sm text-yellow-700 mt-1">{t.auth.dataKeyDescCustom}</p>
                </div>
              </div>
            </div>

            <div>
              <label htmlFor="setup-recovery-key" className="block text-sm font-medium text-gray-700 mb-1">{t.backup.dataKeyLabel}</label>
              <div className="flex gap-2">
                <input
                  id="setup-recovery-key"
                  ref={stepInput}
                  type="text"
                  value={dataKey}
                  readOnly={loading}
                  autoComplete="off"
                  autoCapitalize="off"
                  spellCheck={false}
                  aria-invalid={keyInvalid}
                  aria-describedby={`setup-recovery-desc setup-recovery-hint${keyInvalid ? ' setup-error' : ''}`}
                  onChange={(e) => {
                    setDataKey(e.target.value);
                    setError('');
                  }}
                  className="min-w-0 flex-1 px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent font-mono"
                  placeholder={t.auth.dataKeyCustomPlaceholder}
                  maxLength={32}
                />
                <button
                  type="button"
                  onClick={() => void generateDataKey(false)}
                  disabled={loading}
                  className="shrink-0 px-4 py-3 border border-gray-200 rounded-lg hover:bg-gray-50 transition-colors flex items-center text-gray-600 disabled:opacity-50 disabled:cursor-not-allowed"
                  aria-label={t.auth.randomGenerate}
                  title={t.auth.randomGenerate}
                >
                  <RefreshCw aria-hidden="true" className="w-5 h-5" />
                </button>
              </div>
              <p id="setup-recovery-hint" className="text-xs text-gray-500 mt-1">{t.auth.dataKeyLengthHint}</p>
            </div>

            {keyGroups && (
              <code className="block break-words rounded-lg border border-gray-200 bg-gray-50 p-3 text-center font-mono text-lg font-semibold tracking-wider text-gray-800">
                {keyGroups.join(' ')}
              </code>
            )}

            {error && (
              <div id="setup-error" role="alert" className="flex items-center gap-2 text-red-500 text-sm">
                <AlertCircle aria-hidden="true" className="w-4 h-4 shrink-0" />
                {error}
              </div>
            )}

            <button
              type="submit"
              disabled={loading || !dataKey}
              className="flow-primary w-full"
            >
              {loading ? t.common.loading : t.auth.dataKeyConfirm}
            </button>

            <button
              type="button"
              onClick={() => goBack('password')}
              disabled={loading}
              className="w-full py-2 text-gray-500 hover:text-gray-700 text-sm disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {t.common.back}
            </button>
          </form>
        )}

        {step === 'verify' && (
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              handleVerifyDataKey();
            }}
          >
            <div className="bg-blue-50 border border-blue-200 rounded-lg p-4">
              <p id="setup-verify-desc" className="text-sm text-blue-700">{t.auth.dataKeyVerifyDesc}</p>
            </div>

            <div>
              <label htmlFor="setup-verify-key" className="block text-sm font-medium text-gray-700 mb-1">{t.backup.dataKeyLabel}</label>
              <input
                id="setup-verify-key"
                ref={stepInput}
                type="text"
                value={verifyKey}
                readOnly={loading}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                aria-invalid={keyInvalid}
                aria-describedby={`setup-verify-desc${keyInvalid ? ' setup-error' : ''}`}
                onChange={(e) => {
                  setVerifyKey(e.target.value);
                  setError('');
                }}
                className="w-full px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent font-mono"
                placeholder={t.auth.dataKeyVerifyPlaceholder}
                maxLength={32}
              />
            </div>

            {error && (
              <div id="setup-error" role="alert" className="flex items-center gap-2 text-red-500 text-sm">
                <AlertCircle aria-hidden="true" className="w-4 h-4 shrink-0" />
                {error}
              </div>
            )}

            <button
              type="submit"
              disabled={loading || !verifyKey}
              className="flow-primary flex w-full items-center justify-center gap-2"
            >
              {loading ? (
                t.common.loading
              ) : (
                <>
                  <Check aria-hidden="true" className="w-5 h-5" />
                  {t.common.finish}
                </>
              )}
            </button>

            <button
              type="button"
              onClick={() => goBack('recovery')}
              disabled={loading}
              className="w-full py-2 text-gray-500 hover:text-gray-700 text-sm disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {t.common.back}
            </button>
          </form>
        )}
        </div>
      </div>
    </div>
  );
}
