import { Aws, CfnOutput, Duration, Stack, Validations } from 'aws-cdk-lib';
import type { CfnApi, HttpApi } from 'aws-cdk-lib/aws-apigatewayv2';
import { Policy, PolicyStatement, Role, WebIdentityPrincipal } from 'aws-cdk-lib/aws-iam';
import { Construct } from 'constructs';

import type { Tier } from './standard';

/** The audience a caller's token is issued for: AWS's Security Token Service. */
export const TOKEN_AUDIENCE = 'sts.amazonaws.com';

/**
 * A Unit in a Kubernetes cluster that uses this one, so may call its API.
 * thopus renders each into `infra/operations.ts` from the Units' `uses`
 * and the deploy target they run at.
 */
export interface Caller {
  /** Names the caller's role in the stack's outputs: `CallerRole<id>`. */
  readonly id: string;
  /** The calling Unit. */
  readonly unit: string;
  /** The tier it calls from: only this tier's stack has a role for it. */
  readonly tier: Tier;
  /** The https address that issues its cluster's ServiceAccount tokens. */
  readonly issuer: string;
  readonly namespace: string;
  readonly serviceAccount: string;
}

/**
 * An IAM role for each caller, which it takes with its pod's own
 * short-lived token: no key is made, stored or handed over. The role
 * trusts one ServiceAccount of one cluster, and may only invoke this API.
 *
 * The account must know the cluster's issuer as an IAM OIDC identity
 * provider. A person makes that once for each cluster: an account holds one
 * per issuer, which every stack in it shares, so no stack may own it.
 */
export class Callers extends Construct {
  constructor(scope: Construct, id: string, api: HttpApi, callers: readonly Caller[]) {
    super(scope, id);
    const stack = Stack.of(this);
    // The API whole: every route of it, and no other API.
    const invoke = stack.formatArn({
      service: 'execute-api',
      resource: api.apiId,
      resourceName: '*',
    });
    const apiLogicalId = stack.getLogicalId(api.node.defaultChild as CfnApi);
    for (const caller of callers) {
      // IAM names a provider, and its condition keys, without the scheme.
      const issuer = caller.issuer.replace(/^https:\/\//, '');
      const role = new Role(this, caller.id, {
        description: `${caller.unit} in namespace ${caller.namespace}, calling this API.`,
        maxSessionDuration: Duration.hours(1),
        assumedBy: new WebIdentityPrincipal(
          `arn:${Aws.PARTITION}:iam::${Aws.ACCOUNT_ID}:oidc-provider/${issuer}`,
          {
            StringEquals: {
              [`${issuer}:aud`]: TOKEN_AUDIENCE,
              [`${issuer}:sub`]: `system:serviceaccount:${caller.namespace}:${caller.serviceAccount}`,
            },
          },
        ),
      });
      const policy = new Policy(this, `${caller.id}Invoke`, {
        roles: [role],
        statements: [new PolicyStatement({ actions: ['execute-api:Invoke'], resources: [invoke] })],
      });
      Validations.of(policy).acknowledge({
        id: `AwsSolutions-IAM5[Resource::arn:<AWS::Partition>:execute-api:<AWS::Region>:<AWS::AccountId>:<${apiLogicalId}>/*]`,
        reason:
          'The wildcard is this one API’s stages and routes: a caller may use the API, no other.',
      });
      new CfnOutput(stack, `CallerRole${caller.id}`, {
        value: role.roleArn,
        description: `The role ${caller.unit} calls this API as, from namespace ${caller.namespace}.`,
      });
    }
  }
}
