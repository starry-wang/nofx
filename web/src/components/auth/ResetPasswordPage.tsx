import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useLanguage } from '../../contexts/LanguageContext'
import { t } from '../../i18n/translations'
import { Header } from '../common/Header'
import { ArrowLeft, KeyRound, Copy, Check } from 'lucide-react'
import { toast } from 'sonner'

const RESET_PASSWORD_COMMAND = 'nofx reset-password --email you@example.com'

export function ResetPasswordPage() {
  const { language } = useLanguage()
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const zh = language === 'zh'
  const [copied, setCopied] = useState(false)

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(RESET_PASSWORD_COMMAND)
      setCopied(true)
      toast.success(t('copy', language))
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error(t('copy', language))
    }
  }

  return (
    <div className="min-h-screen" style={{ background: '#f6f8fc' }}>
      <Header simple />

      <div
        className="flex items-center justify-center"
        style={{ minHeight: 'calc(100vh - 80px)' }}
      >
        <div className="w-full max-w-md">
          {/* Back to Login */}
          <button
            onClick={() => navigate('/login')}
            className="flex items-center gap-2 mb-6 text-sm hover:text-[#295be8] transition-colors"
            style={{ color: '#707e92' }}
          >
            <ArrowLeft className="w-4 h-4" />
            {t('backToLogin', language)}
          </button>

          {/* Logo */}
          <div className="text-center mb-8">
            <div
              className="w-16 h-16 mx-auto mb-4 flex items-center justify-center rounded-full"
              style={{ background: 'rgba(41,91,232, 0.1)' }}
            >
              <KeyRound className="w-8 h-8" style={{ color: '#295be8' }} />
            </div>
            <h1 className="text-2xl font-bold" style={{ color: '#192434' }}>
              {t('resetPasswordTitle', language)}
            </h1>
          </div>

          <form className="mb-6 space-y-3 rounded-lg bg-white p-5 text-[#192434]" onSubmit={async e=>{
            e.preventDefault()
            const data = new FormData(e.currentTarget)
            if(data.get('confirm') !== data.get('new_password')) { toast.error(t('passwordMismatch',language)); return }
            setBusy(true)
            try {
              const res = await fetch('/api/reset-password',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email:data.get('email'),new_password:data.get('new_password'),otp_code:data.get('otp_code')})})
              if(!res.ok){toast.error((await res.json()).error || 'Reset failed');return}
              toast.success(zh?'重置成功，请重新登录':'Password updated'); navigate('/login',{replace:true})
            }catch{toast.error(zh?'重置失败，请稍后重试':'Reset failed')}
            finally{setBusy(false)}
          }}>
            <strong>{zh?'已绑定验证器的旧账号':'Existing accounts with OTP'}</strong>
            <input className="w-full rounded border p-2" type="email" name="email" required autoComplete="username" placeholder="Email" />
            <input className="w-full rounded border p-2" type="password" name="new_password" minLength={8} required autoComplete="new-password" placeholder={zh?'新密码（最少 8 位）':'New password (8+ characters)'} />
            <input className="w-full rounded border p-2" type="password" name="confirm" required autoComplete="new-password" placeholder={zh?'确认新密码':'Confirm new password'} />
            <input className="w-full rounded border p-2" name="otp_code" required inputMode="numeric" pattern="[0-9]{6}" autoComplete="one-time-code" placeholder={zh?'6 位动态码':'6-digit OTP'} />
            <button disabled={busy} className="rounded bg-[#295be8] p-2 text-white">{t('resetPasswordTitle',language)}</button>
          </form>
          {/* CLI recovery instructions */}
          <div
            className="rounded-lg p-6"
            style={{ background: '#ffffff', border: '1px solid rgba(25,36,52,0.14)' }}
          >
            <p
              className="text-sm leading-relaxed mb-4"
              style={{ color: '#192434' }}
            >
              {t('resetPasswordCliIntro', language)}
            </p>

            <div
              className="flex items-center justify-between gap-3 rounded-sm px-3 py-3 font-mono text-xs"
              style={{ background: '#edf1f7', border: '1px solid rgba(25,36,52,0.14)' }}
            >
              <code
                className="break-all"
                style={{ color: '#295be8' }}
              >
                {RESET_PASSWORD_COMMAND}
              </code>
              <button
                type="button"
                onClick={handleCopy}
                className="shrink-0 btn-icon"
                style={{ color: '#707e92' }}
                aria-label={t('copy', language)}
              >
                {copied ? (
                  <Check className="w-4 h-4" style={{ color: '#2E8B57' }} />
                ) : (
                  <Copy className="w-4 h-4" />
                )}
              </button>
            </div>

            <p
              className="text-xs leading-relaxed mt-4"
              style={{ color: '#707e92' }}
            >
              {t('resetPasswordCliSecurityNote', language)}
            </p>
          </div>
        </div>
      </div>
    </div>
  )
}
