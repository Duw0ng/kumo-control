import { useState } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { AskDialog } from './AskDialog';
import { copy, type Language } from './i18n';

// The least that opening a port needs. Oracle names each permission.
export const oraclePolicy = `Allow group kumo to inspect private-ips in tenancy
Allow group kumo to read public-ips in tenancy
Allow group kumo to inspect subnets in tenancy
Allow group kumo to inspect security-lists in tenancy
Allow group kumo to manage network-security-groups in tenancy
Allow group kumo to use vnics in tenancy where any {request.permission='VNIC_READ', request.permission='VNIC_UPDATE', request.permission='VNIC_ASSOCIATE_NETWORK_SECURITY_GROUP'}
Allow group kumo to manage vcns in tenancy where any {request.permission='VCN_READ', request.permission='VCN_ATTACH'}`;

export function OracleDialog({
  lang,
  onClose,
  onDone,
}: {
  lang: Language;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = copy[lang];
  const [config, setConfig] = useState('');
  const [key, setKey] = useState('');
  return (
    <AskDialog
      title={t.orConnect}
      action={t.orSave}
      lang={lang}
      onClose={onClose}
      fields={[
        { name: 'password', label: t.password, type: 'password', complete: 'current-password' },
      ]}
      run={async (v) => {
        try {
          await api.setOracle(config, key, v.password || '');
          onDone();
          return '';
        } catch (e) {
          return formatApiError(e, lang);
        }
      }}
    >
      <p>{t.orHelp}</p>
      <details className="risks">
        <summary>{t.orHow}</summary>
        <ol className="steps">
          <li>{t.orStep1}</li>
          <li>{t.orStep2}</li>
          <li>
            {t.orStep3}
            <pre className="command" tabIndex={0}>
              {oraclePolicy}
            </pre>
          </li>
          <li>{t.orStep4}</li>
        </ol>
      </details>
      <label>
        {t.orConfig}
        <textarea
          required
          rows={6}
          autoComplete="off"
          spellCheck={false}
          placeholder={
            '[DEFAULT]\nuser=ocid1.user…\nfingerprint=…\ntenancy=ocid1.tenancy…\nregion=…'
          }
          value={config}
          onChange={(e) => setConfig(e.target.value)}
        />
      </label>
      <label>
        {t.orKey}
        <input
          type="file"
          required
          accept=".pem,.key"
          onChange={(e) => {
            const file = e.target.files?.[0];
            setKey('');
            if (file && file.size < 20000) void file.text().then(setKey);
          }}
        />
      </label>
      <p className="muted tiny">{t.orKeyHelp}</p>
    </AskDialog>
  );
}
