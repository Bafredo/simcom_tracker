import {test} from 'node:test';import assert from 'node:assert/strict';import {applyEvent,isOnline,locationOf} from './device.js';
test('absent telemetry is neither live nor located',()=>{assert.equal(isOnline({}),false);assert.equal(locationOf({}),null)});
test('live envelope preserves zero battery and observation time',()=>{const timestamp='2026-10-09T12:00:00Z';const [device]=applyEvent([{deviceUuid:'a'}],{type:'TELEMETRY_UPDATE',deviceId:'a',data:{latitude:0,longitude:12,battery:0,timestamp}});assert.equal(device.latestLocation.battery,0);assert.equal(device.latestLocation.timestamp,timestamp)});
test('late replay never regresses latest position',()=>{const original={deviceUuid:'a',latestLocation:{timestamp:'2026-10-09T12:00:00Z',latitude:1,longitude:2}};assert.equal(applyEvent([original],{type:'TELEMETRY_UPDATE',deviceId:'a',data:{timestamp:'2026-10-08T12:00:00Z'}})[0],original)});

import {readFileSync} from 'node:fs';
const fixtures=JSON.parse(readFileSync(new URL('../../contracts/device-fixtures.json',import.meta.url)));
for(const fixture of fixtures) test(`shared contract: ${fixture.name}`,()=>{
 assert.equal(Boolean(locationOf(fixture.device)),fixture.expectedLocation);
 assert.equal(locationOf(fixture.device)?.battery ?? null,fixture.expectedBattery);
});
