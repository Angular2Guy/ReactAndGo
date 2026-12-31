/*
  - Copyright 2022 Sven Loesekann
    Licensed under the Apache License, Version 2.0 (the "License");
    you may not use this file except in compliance with the License.
    You may obtain a copy of the License at
    http://www.apache.org/licenses/LICENSE-2.0
    Unless required by applicable law or agreed to in writing, software
    distributed under the License is distributed on an "AS IS" BASIS,
    WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
    See the License for the specific language governing permissions and
    limitations under the License.
*/
import * as React from 'react';
import { Box, CircularProgress, Tab, Tabs } from '@mui/material';
import { lazy, Suspense, useEffect, useRef, useState, type SyntheticEvent } from 'react';
import type { TableDataRow } from '../data-table/data-table';
import GlobalState from '../GlobalState';
//import styles from './main.module.css';
import { useNavigate } from 'react-router';
import { fetchGasStations, fetchPriceAvgs, fetchTimeSlots, fetchUserNotifications } from '../api/http-client';
import { type TimeSlot } from '../model/time-slot-response';
import { type GsValue } from '../model/gs-point';
import { type MyDataJson } from '../model/my-data-json';
import { useAtom } from "jotai";
import { useTranslation } from 'react-i18next';

const loadDataTable = () => import('../data-table/data-table');
const loadChart = () => import('../chart/chart');
const loadGsMap = () => import('../gs-map/gs-map');
const DataTable = lazy(loadDataTable);
const Chart = lazy(loadChart);
const GsMap = lazy(loadGsMap);

const prefetchTab = (tab: number) => {
  if (tab === 1) {
    void loadChart();
    void loadDataTable();
  } else if (tab === 2) {
    void loadGsMap();
  } else {
    void loadDataTable();
  }
};

const isAbortError = (error: unknown): boolean => {
  return typeof error === 'object' && error !== null && 'name' in error && (error as { name?: string }).name === 'AbortError';
}

export default function Main() {
  const navigate = useNavigate();
  const { t } = useTranslation();
  const controllerRef = useRef<AbortController | null>(null);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const startTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const getDataRef = useRef<(newValue: number) => void>(() => undefined);
  const [value, setValue] = useState(0);
  const [first, setFirst] = useState(true);
  const [rows, setRows] = useState([] as TableDataRow[]);
  const [avgTimeSlots, setAvgTimeSlots] = useState([] as TimeSlot[])
  const [gsValues, setGsValues] = useState([] as GsValue[]);
  const [globalJwtTokenState, setGlobalJwtTokenState] = useAtom(GlobalState.jwtTokenState);
  const [globalUserUuidState, setGlobalUserUuidState] = useAtom(GlobalState.userUuidState);
  const [globalUserDataState, setGlobalUserDataState] = useAtom(GlobalState.userDataState);

  const handleTabChange = (event: SyntheticEvent, newValue: number) => {
    setValue(newValue);
    if (timerRef.current) {
      clearInterval(timerRef.current);
    }
    getDataRef.current(newValue);
    timerRef.current = setInterval(() => getDataRef.current(newValue), 10000);
  }

  const formatPostCode = (myPlz: number) => {
    return '00000'.substring(0, 5 - myPlz?.toString()?.length > 0 ? myPlz?.toString()?.length : 0) + myPlz.toString();
  }

  const getData = (newValue: number) => {
    if (globalJwtTokenState?.length < 10 || globalUserUuidState?.length < 10) {
      navigate('/');
      return;
    }
    controllerRef.current?.abort();
    const controller = new AbortController();
    controllerRef.current = controller;
    const jwtToken = !!GlobalState.jwtToken ? GlobalState.jwtToken : globalJwtTokenState;
    if (newValue === 0 || newValue === 2) {
      void fetchSearchLocation(jwtToken, controller);
    } else {
      void fetchLastMatches(jwtToken, controller);
    }
  }
  getDataRef.current = getData;

  const fetchSearchLocation = async (jwtToken: string, controller: AbortController) => {
    try {
      const result = await fetchGasStations(navigate, jwtToken, controller, globalUserDataState);
      if (controller.signal.aborted) return;
      const myResult = result.filter(value => value?.GasPrices?.length > 0).map(value => {
        return value;
      }).map(value => ({
        location: value.Place + ' ' + value.Brand + ' ' + value.Street + ' ' + value.HouseNumber, e5: value.GasPrices[0].E5,
        e10: value.GasPrices[0].E10, diesel: value.GasPrices[0].Diesel, date: new Date(Date.parse(value.GasPrices[0].Date)), longitude: value.Longitude, latitude: value.Latitude
      } as TableDataRow));
      const myPostcode = formatPostCode(globalUserDataState.PostCode);
      const myJson = await fetchPriceAvgs(navigate, jwtToken, controller, myPostcode);
      if (controller.signal.aborted) return;
      const rowCounty = ({
        location: myJson.County, e5: Math.round(myJson.CountyAvgE5), e10: Math.round(myJson.CountyAvgE10), diesel: Math.round(myJson.CountyAvgDiesel), date: new Date(), longitude: 0, latitude: 0
      } as TableDataRow);
      const rowState = ({
        location: myJson.State, e5: Math.round(myJson.StateAvgE5), e10: Math.round(myJson.StateAvgE10), diesel: Math.round(myJson.StateAvgDiesel), date: new Date(), longitude: 0, latitude: 0
      } as TableDataRow);
      const resultRows = [rowCounty, rowState, ...myResult]
      setRows(resultRows);
      setGsValues(myResult);
    } catch (error) {
      if (!isAbortError(error)) {
        console.error(error);
      }
    } finally {
      if (controllerRef.current === controller) {
        controllerRef.current = null;
      }
    }
  }

  const fetchLastMatches = async (jwtToken: string, controller: AbortController) => {
    try {
      const myResult = await fetchUserNotifications(navigate, jwtToken, controller, globalUserUuidState);
      if (controller.signal.aborted) return;
      const result2 = myResult?.map(value => {
        return (JSON.parse(value?.DataJson) as MyDataJson[])?.map(value2 => {
          return {
            location: value2.Place + ' ' + value2.Brand + ' ' + value2.Street + ' ' + value2.HouseNumber,
            e5: value2.E5, e10: value2.E10, diesel: value2.Diesel, date: new Date(Date.parse(value2.Timestamp)), longitude: 0, latitude: 0
          } as TableDataRow;
        });
      })?.flat() || [];
      setRows(result2);
      const myPostcode = formatPostCode(globalUserDataState.PostCode);
      const myJson1 = await fetchTimeSlots(navigate, jwtToken, controller, myPostcode);
      if (controller.signal.aborted) return;
      const timeSlots = [] as TimeSlot[];
      timeSlots.push(...myJson1.filter(myValue => myValue.AvgDiesel > 10).map(myValue => {
        const dieselTimeSlot = { x: '00.00', diesel: 0, e10: 0, e5: 0 } as TimeSlot;
        const myDate = new Date(myValue.StartDate);
        const minutes = myDate.getMinutes().toString().padStart(2, '0');
        dieselTimeSlot.x = '' + myDate.getHours() + ':' + minutes;
        dieselTimeSlot.diesel = myValue.AvgDiesel / 1000;
        dieselTimeSlot.e10 = myValue.AvgE10 / 1000;
        dieselTimeSlot.e5 = myValue.AvgE5 / 1000;
        return dieselTimeSlot;
      }));
      setAvgTimeSlots(timeSlots);
    } catch (error) {
      if (!isAbortError(error)) {
        console.error(error);
      }
    } finally {
      if (controllerRef.current === controller) {
        controllerRef.current = null;
      }
    }
  }

  // eslint-disable-next-line
  useEffect(() => {
    if (globalJwtTokenState?.length > 10 && globalUserUuidState?.length > 10 && first) {
      startTimeoutRef.current = setTimeout(() => handleTabChange({} as unknown as SyntheticEvent, value), 3000);
      setFirst(false);
    }
  });

  useEffect(() => {
    return () => {
      if (startTimeoutRef.current) {
        clearTimeout(startTimeoutRef.current);
      }
      if (timerRef.current) {
        clearInterval(timerRef.current);
      }
      controllerRef.current?.abort();
    };
  }, []);

  return (<Box sx={{ width: '100%' }}>
    <Tabs value={value} onChange={handleTabChange} centered={true}>
      <Tab label={t('table.currentPrices')} onMouseEnter={() => prefetchTab(0)} />
      <Tab label={t('table.lastPriceMatches')} onMouseEnter={() => prefetchTab(1)} />
      <Tab label={t('table.currentPriceMap')} onMouseEnter={() => prefetchTab(2)} />
    </Tabs>
    <Suspense fallback={<Box sx={{ display: 'flex', justifyContent: 'center', p: 2 }}><CircularProgress /></Box>}>
      {value === 0 &&
         <DataTable diesel={t('table.diesel')} e10={t('table.e10')} e5={t('table.e5')} location={t('table.location')} showAverages={true} time={t('table.time')} rows={rows}></DataTable>}    
      {value === 1 &&
        <Chart timeSlots={avgTimeSlots}></Chart>}      
      {value === 1 &&
        <DataTable diesel={t('table.diesel')} e10={t('table.e10')} e5={t('table.e5')} location={t('table.location')} showAverages={true} time={t('table.time')} rows={rows}></DataTable>}      
      {value === 2 &&
        <GsMap gsValues={gsValues} center={globalUserDataState}></GsMap>}      
    </Suspense>
  </Box>);
}
