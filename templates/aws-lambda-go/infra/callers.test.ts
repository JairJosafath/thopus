import { App, Stack } from 'aws-cdk-lib';
import { Match, Template } from 'aws-cdk-lib/assertions';
import { describe, expect, it } from 'vitest';

import { ApiStack } from './api_stack';
import type { Caller } from './callers';
import type { Operations, Tier } from './standard';

const OPERATIONS: Operations = {
  backups: { retentionDays: 35, copyToRegion: '' },
  recovery: { rpo: '1h', rto: '4h' },
  alerts: { email: '' },
};

const WEB: Caller = {
  id: 'a1b2c3d4e5f6',
  unit: 'web',
  tier: 'development',
  issuer: 'https://oidc.example.com/id/dev',
  namespace: 'shop-dev',
  serviceAccount: 'web',
};
const REPORT: Caller = {
  ...WEB,
  id: '0f1e2d3c4b5a',
  unit: 'report',
  serviceAccount: 'report',
};

function build(tier: Tier, callers: readonly Caller[]): { app: App; stack: Stack } {
  const app = new App();
  const stack = new ApiStack(app, 'test', {
    tier,
    operations: OPERATIONS,
    dataStores: [],
    callers,
  });
  return { app, stack };
}

function synth(tier: Tier, callers: readonly Caller[]): Template {
  return Template.fromStack(build(tier, callers).stack);
}

/** The roles a web identity may take, by logical id. */
function callerRoles(template: Template): string[] {
  return Object.entries(template.findResources('AWS::IAM::Role'))
    .filter(([, role]) => JSON.stringify(role).includes('sts:AssumeRoleWithWebIdentity'))
    .map(([id]) => id);
}

describe('Callers', () => {
  it('trusts one ServiceAccount of one cluster, by its token for AWS', () => {
    const template = synth('development', [WEB]);
    expect(callerRoles(template)).toHaveLength(1);
    template.hasResourceProperties('AWS::IAM::Role', {
      AssumeRolePolicyDocument: {
        Version: '2012-10-17',
        Statement: [
          {
            Effect: 'Allow',
            Action: 'sts:AssumeRoleWithWebIdentity',
            Principal: {
              Federated: {
                'Fn::Join': [
                  '',
                  [
                    'arn:',
                    { Ref: 'AWS::Partition' },
                    ':iam::',
                    { Ref: 'AWS::AccountId' },
                    ':oidc-provider/oidc.example.com/id/dev',
                  ],
                ],
              },
            },
            Condition: {
              StringEquals: {
                'oidc.example.com/id/dev:aud': 'sts.amazonaws.com',
                'oidc.example.com/id/dev:sub': 'system:serviceaccount:shop-dev:web',
              },
            },
          },
        ],
      },
      ManagedPolicyArns: Match.absent(),
    });
  });

  it('lets each caller invoke this API and nothing else', () => {
    const template = synth('development', [WEB, REPORT]);
    const [api] = Object.keys(template.findResources('AWS::ApiGatewayV2::Api'));
    const roles = callerRoles(template);
    expect(roles).toHaveLength(2);
    const policies = Object.values(template.findResources('AWS::IAM::Policy')) as {
      Properties: { Roles: { Ref: string }[]; PolicyDocument: { Statement: unknown[] } };
    }[];
    for (const role of roles) {
      const own = policies.filter(({ Properties }) =>
        Properties.Roles.some(({ Ref }) => Ref === role),
      );
      expect(own.flatMap(({ Properties }) => Properties.PolicyDocument.Statement)).toEqual([
        {
          Effect: 'Allow',
          Action: 'execute-api:Invoke',
          Resource: {
            'Fn::Join': [
              '',
              [
                'arn:',
                { Ref: 'AWS::Partition' },
                ':execute-api:',
                { Ref: 'AWS::Region' },
                ':',
                { Ref: 'AWS::AccountId' },
                ':',
                { Ref: api },
                '/*',
              ],
            ],
          },
        },
      ]);
    }
  });

  it('outputs each role under its caller, for thopus to hand to it', () => {
    const template = synth('development', [WEB, REPORT]);
    for (const { id } of [WEB, REPORT]) {
      template.hasOutput(`CallerRole${id}`, {
        Value: { 'Fn::GetAtt': [Match.stringLikeRegexp(id), 'Arn'] },
      });
    }
  });

  it('has no role for a caller of another tier, nor without callers', () => {
    expect(callerRoles(synth('production', [WEB]))).toEqual([]);
    expect(callerRoles(synth('development', []))).toEqual([]);
  });

  it('makes no key and no user', () => {
    const template = synth('development', [WEB]);
    template.resourceCountIs('AWS::IAM::AccessKey', 0);
    template.resourceCountIs('AWS::IAM::User', 0);
  });
});
