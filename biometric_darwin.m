//go:build darwin && !ios

#import <Foundation/Foundation.h>
#import <LocalAuthentication/LocalAuthentication.h>
#import <Security/Security.h>
#include "_cgo_export.h"

static NSString *const kService = @"dev.kaki.keeweb.fingerprint";

int bioAvailableM(void) {
	LAContext *ctx = [[LAContext alloc] init];
	NSError *err = nil;
	return [ctx canEvaluatePolicy:LAPolicyDeviceOwnerAuthenticationWithBiometrics error:&err] ? 1 : 0;
}

// bioAuthM asks for the fingerprint and answers through goBioAuthDone.
void bioAuthM(const char *reason, long long id) {
	LAContext *ctx = [[LAContext alloc] init];
	ctx.localizedCancelTitle = @"Use the password";
	NSString *why = [NSString stringWithUTF8String:reason];
	[ctx evaluatePolicy:LAPolicyDeviceOwnerAuthenticationWithBiometrics
	    localizedReason:why
	              reply:^(BOOL ok, NSError *err) {
		if (ok) {
			goBioAuthDone(id, 0, NULL);
			return;
		}
		const char *msg = err.localizedDescription.UTF8String;
		goBioAuthDone(id, (int)(err.code == 0 ? -1 : err.code), (char *)msg);
	}];
}

static NSDictionary *query(const char *account) {
	return @{
		(__bridge id)kSecClass : (__bridge id)kSecClassGenericPassword,
		(__bridge id)kSecAttrService : kService,
		(__bridge id)kSecAttrAccount : [NSString stringWithUTF8String:account],
	};
}

int bioKeyPut(const char *account, const void *key, int n) {
	SecItemDelete((__bridge CFDictionaryRef)query(account));
	NSMutableDictionary *q = [query(account) mutableCopy];
	q[(__bridge id)kSecValueData] = [NSData dataWithBytes:key length:n];
	q[(__bridge id)kSecAttrAccessible] = (__bridge id)kSecAttrAccessibleWhenUnlockedThisDeviceOnly;
	return (int)SecItemAdd((__bridge CFDictionaryRef)q, NULL);
}

// bioKeyGet copies the key into out and returns its length, or -1 when there is none.
int bioKeyGet(const char *account, void *out, int cap) {
	NSMutableDictionary *q = [query(account) mutableCopy];
	q[(__bridge id)kSecReturnData] = @YES;
	q[(__bridge id)kSecMatchLimit] = (__bridge id)kSecMatchLimitOne;
	CFTypeRef res = NULL;
	if (SecItemCopyMatching((__bridge CFDictionaryRef)q, &res) != errSecSuccess || res == NULL) {
		return -1;
	}
	NSData *data = (__bridge_transfer NSData *)res;
	if ((int)data.length > cap) {
		return -1;
	}
	memcpy(out, data.bytes, data.length);
	return (int)data.length;
}

void bioKeyDel(const char *account) {
	SecItemDelete((__bridge CFDictionaryRef)query(account));
}
