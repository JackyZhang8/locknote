import { useState } from 'react';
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

  const handleSetPassword = async () => {
    setError('');

    if (password.length < 6) {
      setError(t.settings.passwordMinLength);
      return;
    }

    if (password !== confirmPassword) {
      setError(t.settings.passwordMismatch);
      return;
    }

    try {
      const key = await App.GenerateDataKey();
      setDataKey(key);
      setStep('recovery');
    } catch (err) {
      setError(`${t.auth.setupFailed}：${translateAppError(err, t)}`);
    }
  };

  const handleConfirmDataKey = async () => {
    setError('');

    if (!isValidRecoveryKey(dataKey)) {
      setError(t.auth.dataKeyLengthError);
      return;
    }
    setDataKey(normalizeRecoveryKey(dataKey));

    setStep('verify');
  };

  const handleVerifyDataKey = async () => {
    setError('');

    if (normalizeRecoveryKey(verifyKey) !== normalizeRecoveryKey(dataKey)) {
      setError(t.auth.dataKeyMismatch);
      return;
    }

    setLoading(true);
    try {
      const result = await App.SetupPassword(password, hint, dataKey);
      if (result) {
        setFirstRun(false);
        setUnlocked(true);
      } else {
        setError(t.auth.setupFailed);
      }
    } catch (err) {
      setError(`${t.auth.setupFailed}：${translateAppError(err, t)}`);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="h-screen overflow-y-auto flex flex-col bg-background px-4 py-6">
      <div className="my-auto self-center shrink-0 w-full max-w-md">
        {step === 'password' && (
          <div className="mb-3 flex justify-end">
            <div className="inline-flex flex-wrap items-center justify-end gap-1 p-1 rounded-xl border border-gray-200 bg-white shadow-sm">
              <button
                type="button"
                onClick={() => setLanguage('zh-CN')}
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
                onClick={() => setLanguage('zh-TW')}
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
                onClick={() => setLanguage('en-US')}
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

        <h1 className="text-2xl font-bold text-center text-gray-800 mb-2">{t.auth.welcome}</h1>
        <p className="text-center text-gray-500 mb-6">{t.auth.setupPasswordDesc}</p>

        {step === 'password' && (
          <div className="space-y-4">
            <div>
              <label className="block text-sm font-medium text-gray-700 mb-1">{t.auth.setupPassword}</label>
              <div className="relative">
                <input
                  type={showPassword ? 'text' : 'password'}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="w-full px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent"
                  placeholder={t.auth.passwordPlaceholderMin}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600"
                >
                  {showPassword ? <EyeOff className="w-5 h-5" /> : <Eye className="w-5 h-5" />}
                </button>
              </div>
            </div>

            <div>
              <label className="block text-sm font-medium text-gray-700 mb-1">{t.settings.confirmPassword}</label>
              <input
                type={showPassword ? 'text' : 'password'}
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                className="w-full px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent"
                placeholder={t.auth.confirmPasswordPlaceholder}
              />
            </div>

            <div>
              <label className="block text-sm font-medium text-gray-700 mb-1">{t.auth.passwordHint}</label>
              <input
                type="text"
                value={hint}
                onChange={(e) => setHint(e.target.value)}
                className="w-full px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent"
                placeholder={t.auth.passwordHintPlaceholder}
              />
            </div>

            {error && (
              <div className="flex items-center gap-2 text-red-500 text-sm">
                <AlertCircle className="w-4 h-4" />
                {error}
              </div>
            )}

            <button
              onClick={handleSetPassword}
              disabled={loading || !password || !confirmPassword}
              className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {loading ? t.common.loading : t.common.next}
            </button>
          </div>
        )}

        {step === 'recovery' && (
          <div className="space-y-4">
            <div className="bg-yellow-50 border border-yellow-200 rounded-lg p-4">
              <div className="flex items-start gap-3">
                <Key className="w-5 h-5 text-yellow-600 mt-0.5" />
                <div>
                  <h3 className="font-medium text-yellow-800">{t.auth.dataKeyTitle}</h3>
                  <p className="text-sm text-yellow-700 mt-1">{t.auth.dataKeyDescCustom}</p>
                </div>
              </div>
            </div>

            <div>
              <label className="block text-sm font-medium text-gray-700 mb-1">{t.auth.dataKeyLabel}</label>
              <div className="flex gap-2">
                <input
                  type="text"
                  value={dataKey}
                  onChange={(e) => setDataKey(e.target.value)}
                  className="min-w-0 flex-1 px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent font-mono tracking-wider"
                  placeholder={t.auth.dataKeyCustomPlaceholder}
                  maxLength={32}
                />
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      const key = await App.GenerateDataKey();
                      setDataKey(key);
                    } catch (err) {
                      setError(`${t.auth.setupFailed}：${translateAppError(err, t)}`);
                    }
                  }}
                  className="px-4 py-3 border border-gray-200 rounded-lg hover:bg-gray-50 transition-colors flex items-center gap-2 text-gray-600"
                  title={t.auth.randomGenerate}
                >
                  <RefreshCw className="w-5 h-5" />
                </button>
              </div>
              <p className="text-xs text-gray-500 mt-1">{t.auth.dataKeyLengthHint}</p>
            </div>

            {error && (
              <div className="flex items-center gap-2 text-red-500 text-sm">
                <AlertCircle className="w-4 h-4" />
                {error}
              </div>
            )}

            <button
              onClick={handleConfirmDataKey}
              disabled={!isValidRecoveryKey(dataKey)}
              className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {t.common.next}
            </button>

            <button
              onClick={() => setStep('password')}
              className="w-full py-2 text-gray-500 hover:text-gray-700 text-sm"
            >
              {t.common.back}
            </button>
          </div>
        )}

        {step === 'verify' && (
          <div className="space-y-4">
            <div className="bg-blue-50 border border-blue-200 rounded-lg p-4">
              <p className="text-sm text-blue-700">{t.auth.dataKeyVerifyDesc}</p>
            </div>

            <div>
              <label className="block text-sm font-medium text-gray-700 mb-1">{t.auth.dataKeyLabel}</label>
              <input
                type="text"
                value={verifyKey}
                onChange={(e) => setVerifyKey(e.target.value)}
                className="w-full px-4 py-3 border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent font-mono text-center tracking-wider"
                placeholder={t.auth.dataKeyVerifyPlaceholder}
                maxLength={32}
              />
            </div>

            {error && (
              <div className="flex items-center gap-2 text-red-500 text-sm">
                <AlertCircle className="w-4 h-4" />
                {error}
              </div>
            )}

            <button
              onClick={handleVerifyDataKey}
              disabled={loading || !isValidRecoveryKey(verifyKey)}
              className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors flex items-center justify-center gap-2"
            >
              {loading ? (
                t.common.loading
              ) : (
                <>
                  <Check className="w-5 h-5" />
                  {t.common.finish}
                </>
              )}
            </button>

            <button
              onClick={() => setStep('recovery')}
              className="w-full py-2 text-gray-500 hover:text-gray-700 text-sm"
            >
              {t.common.back}
            </button>
          </div>
        )}
        </div>
      </div>
    </div>
  );
}
