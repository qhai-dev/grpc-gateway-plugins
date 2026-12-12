/* eslint-disable */
// @ts-nocheck
/*
* This file is a generated Typescript file for GRPC Gateway, DO NOT MODIFY
*/

import * as fm from "../../fetch.pb"
import * as GoogleProtobufTimestamp from "../../google/protobuf/timestamp.pb"

type Absent<T, K extends keyof T> = { [k in Exclude<keyof T, K>]?: undefined };
type OneOf<T> =
  | { [k in keyof T]?: undefined }
  | (
    keyof T extends infer K ?
      (K extends string & keyof T ? { [k in K]: T[K] } & Absent<T, K>
        : never)
    : never);

export enum WidgetNestedState {
  STATE_UNSPECIFIED = "STATE_UNSPECIFIED",
  STATE_ON = "STATE_ON",
}

export type WidgetNested = {
  code?: string
  state?: WidgetNestedState
}


type BaseWidget = {
  id?: string
  createdAt?: GoogleProtobufTimestamp.Timestamp
  payload?: Uint8Array
  labels?: {[key: number]: string}
  name?: string
  tags?: string[]
}

export type Widget = BaseWidget
  & OneOf<{ simple: string; nested: WidgetNested }>


type BaseMultiChoice = {
}

export type MultiChoice = BaseMultiChoice
  & OneOf<{ a1: string; a2: string }>
  & OneOf<{ b1: number; b2: number }>

export class WidgetService {
  static GetWidget(req: Widget, initReq?: fm.InitReq): Promise<Widget> {
    return fm.fetchReq<Widget, Widget>(`/v1/widgets/${req["id"]}?${fm.renderURLSearchParams(req, ["id"])}`, {...initReq, method: "GET"})
  }
  static CreateWidget(req: Widget, initReq?: fm.InitReq): Promise<Widget> {
    return fm.fetchReq<Widget, Widget>(`/v1/widgets`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)})
  }
  static Ping(req: Widget, initReq?: fm.InitReq): Promise<Widget> {
    return fm.fetchReq<Widget, Widget>(`/compare.v1.WidgetService/Ping`, {...initReq, method: "POST", body: JSON.stringify(req, fm.replacer)})
  }
}