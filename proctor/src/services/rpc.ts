import {
  Code,
  ConnectError,
  createClient,
  type Client,
  type Interceptor,
} from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import { create, type DescService } from '@bufbuild/protobuf'
import { UUIDSchema, type UUID } from '@/proto/franklyn/common/v1/common_pb'
import { BadRequestSchema } from '@/proto/google/rpc/error_details_pb'
import { ViolationsSchema } from '@/proto/buf/validate/validate_pb'
import { useKeycloakStore } from '@/stores/KeycloakStore'

const authInterceptor: Interceptor = (next) => async (req) => {
  const kc = useKeycloakStore()
  try {
    await kc.keycloak.updateToken(30)
  } catch {
    await kc.keycloak.login()
  }
  if (kc.keycloak.token) {
    req.header.set('Authorization', `Bearer ${kc.keycloak.token}`)
  }
  return next(req)
}

const transport = createConnectTransport({
  baseUrl: '/api',
  interceptors: [authInterceptor],
})

export function rpcClient<T extends DescService>(service: T): Client<T> {
  return createClient(service, transport)
}

export function uuid(id: string): UUID {
  return create(UUIDSchema, { id })
}

export function required<T>(value: T | undefined, what: string): T {
  if (value === undefined) throw new ConnectError(`response is missing ${what}`, Code.Internal)
  return value
}

const USER_FACING_CODES = new Set([
  Code.Unauthenticated,
  Code.PermissionDenied,
  Code.NotFound,
  Code.InvalidArgument,
  Code.FailedPrecondition,
])

export type FieldErrors = Partial<Record<string, string>>

export interface FormError {
  message: string
  fields: FieldErrors
}

function fieldViolations(error: ConnectError): { field: string; description: string }[] {
  return [
    ...error
      .findDetails(BadRequestSchema)
      .flatMap((detail) => detail.fieldViolations)
      .map((v) => ({ field: v.field, description: v.description })),
    ...error
      .findDetails(ViolationsSchema)
      .flatMap((detail) => detail.violations)
      .map((v) => ({
        field: v.field?.elements.map((e) => e.fieldName).join('.') ?? '',
        description: v.message,
      })),
  ]
}

export function formError(
  err: unknown,
  fallback: string,
  formFields: readonly string[] = [],
): FormError {
  const error = ConnectError.from(err)
  const fields: FieldErrors = {}
  const unmatched: string[] = []
  for (const { field, description } of fieldViolations(error)) {
    if (formFields.includes(field)) fields[field] ??= description
    else unmatched.push(field ? `${field} ${description}` : description)
  }
  if (unmatched.length > 0) {
    return { message: `${fallback}:\n${unmatched.map((v) => `- ${v}`).join('\n')}`, fields }
  }
  if (Object.keys(fields).length > 0) return { message: '', fields }
  if (USER_FACING_CODES.has(error.code)) {
    return { message: `${fallback}: ${error.rawMessage}`, fields }
  }
  return { message: fallback, fields }
}

export function describeError(err: unknown, fallback: string): string {
  return formError(err, fallback).message
}
