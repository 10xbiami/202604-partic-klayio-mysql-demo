export function defaultConnectionForm() {
  return {
    name: '',
    klaviyo_api_key: '',
    scope: 'accounts:read profiles:read',
    host: 'mysql',
    port: 3306,
    database: 'klaviyo_test',
    username: 'klaviyo_user',
    password: '',
  }
}

export function connectionPayload(form) {
  return {
    name: form.name || undefined,
    klaviyo_api_key: form.klaviyo_api_key || undefined,
    mysql: {
      host: form.host,
      port: Number(form.port || 3306),
      database: form.database,
      username: form.username,
      password: form.password,
    },
  }
}
